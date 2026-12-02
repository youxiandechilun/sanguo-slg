using System;
using System.Collections.Generic;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.Domains.Shared;
using Sanguo.Network;

namespace Sanguo.Domains.Formation
{
    public sealed class FormationService
    {
        private readonly GameHttpClient _http;
        private readonly RoleOperationGate _gate;
        private readonly DraftValidator _validator;

        public FormationService(GameHttpClient http, IEnumerable<int> formationIds = null)
        {
            _http = http;
            _gate = new RoleOperationGate(http);
            _validator = new DraftValidator(formationIds);
        }

        public FormationStore Store { get; } = new FormationStore();
        public void ResetRole() => _gate.Reset(Store.Reset);
        public FormationValidation Validate(FormationMode mode, FormationDraft draft) => _validator.Validate(mode, draft);

        public Task<FormationSnapshot> RefreshAsync(CancellationToken cancellationToken = default) =>
            _gate.RunAsync(async scope =>
            {
                var result = await FormationApi.ListAsync(scope);
                scope.Commit(() => Store.SetPresets(result));
                return Store.Snapshot;
            }, cancellationToken);

        public Task<IReadOnlyList<OwnedGeneral>> RefreshOwnedAsync(CancellationToken cancellationToken = default) =>
            _gate.RunAsync(async scope =>
            {
                var result = await FormationApi.OwnedAsync(scope);
                scope.Commit(() => Store.SetOwned(result));
                return Store.Snapshot.Owned;
            }, cancellationToken);

        public Task<long> SaveAsync(FormationMode mode, long version, FormationDraft draft, string requestId = null,
            CancellationToken cancellationToken = default)
        {
            if (version < 0) throw new ArgumentOutOfRangeException(nameof(version));
            var validation = Validate(mode, draft);
            if (validation != FormationValidation.Valid)
                throw new ArgumentException($"编队草稿校验失败（{validation}）。", nameof(draft));

            var id = requestId ?? _http.NewRequestId();
            var routeMode = FormationApi.Name(mode);
            return _gate.RunAsync(async scope =>
            {
                var result = await FormationApi.SaveAsync(scope, id, routeMode, version, draft);
                scope.Commit(() => Store.UpsertPreset(routeMode, result.Version, draft));
                return result.Version;
            }, cancellationToken);
        }

        public Task<long> PublishDefenseAsync(long arenaPresetVersion, string requestId = null,
            CancellationToken cancellationToken = default)
        {
            if (arenaPresetVersion <= 0) throw new ArgumentOutOfRangeException(nameof(arenaPresetVersion));
            var id = requestId ?? _http.NewRequestId();
            return _gate.RunAsync(async scope =>
            {
                var result = await FormationApi.PublishDefenseAsync(scope, id, arenaPresetVersion);
                scope.Commit(() => Store.SetPublished(result.Version));
                return result.Version;
            }, cancellationToken);
        }

        public Task<DefenseSnapshot> RefreshDefenseAsync(CancellationToken cancellationToken = default) =>
            _gate.RunAsync(async scope =>
            {
                var snapshot = await FormationApi.GetDefenseAsync(scope);
                scope.Commit(() => Store.SetDefense(snapshot));
                return snapshot;
            }, cancellationToken);
    }
}
