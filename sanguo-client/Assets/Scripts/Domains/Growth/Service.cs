using System;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.Domains.Shared;
using Sanguo.Network;

namespace Sanguo.Domains.Growth
{
    public sealed class GrowthService
    {
        private readonly GameHttpClient _http;
        private readonly RoleOperationGate _gate;

        public GrowthService(GameHttpClient http)
        {
            _http = http;
            _gate = new RoleOperationGate(http);
        }

        public GrowthStore Store { get; } = new GrowthStore();
        public void ResetRole() => _gate.Reset(Store.Reset);

        public Task<GrowthStatus> RefreshAsync(int generalId = 0, string instanceId = null,
            CancellationToken cancellationToken = default) =>
            _gate.RunAsync(scope => RefreshStatusAsync(scope, generalId, instanceId), cancellationToken);

        public Task<GrowthSnapshot> RefreshItemsAsync(CancellationToken cancellationToken = default) =>
            _gate.RunAsync(scope => RefreshItemsPageAsync(scope, 0), cancellationToken);

        public Task<GrowthSnapshot> LoadMoreItemsAsync(CancellationToken cancellationToken = default) =>
            _gate.RunAsync(scope =>
            {
                var snapshot = Store.Snapshot;
                if (snapshot.RequiresItemRefresh) return RefreshItemsPageAsync(scope, 0);
                return snapshot.NextAfterId == 0
                    ? Task.FromResult(snapshot)
                    : RefreshItemsPageAsync(scope, snapshot.NextAfterId);
            }, cancellationToken);

        public Task<RebirthPreview> PreviewRebirthAsync(int generalId, CancellationToken cancellationToken = default) =>
            _gate.RunAsync(scope => GrowthApi.RebirthPreviewAsync(scope, generalId), cancellationToken);

        public Task<InheritancePreview> PreviewInheritanceAsync(int generalId, int targetId, CancellationToken cancellationToken = default)
        {
            if (generalId <= 0 || targetId <= 0 || generalId == targetId)
                throw new ArgumentException("请选择另一名已拥有的武将。");
            return _gate.RunAsync(scope => GrowthApi.InheritancePreviewAsync(scope, generalId, targetId), cancellationToken);
        }

        public Task<GrowthReceipt> ApplyAsync(GrowthOperation operation, string requestId = null,
            CancellationToken cancellationToken = default)
        {
            if (operation == null) throw new ArgumentNullException(nameof(operation));

            var id = requestId ?? _http.NewRequestId();
            return _gate.RunAsync(async scope =>
            {
                var receipt = await GrowthApi.ApplyAsync(scope, id, operation);
                var changesState = operation.Action is not (GrowthAction.Inspect or GrowthAction.Preview);
                scope.Commit(() => Store.SetReceipt(receipt, changesState));
                if (changesState)
                    await RefreshStatusAsync(scope, operation.GeneralId, null);
                return receipt;
            }, cancellationToken);
        }

        private async Task<GrowthStatus> RefreshStatusAsync(RoleOperationGate.Scope scope, int generalId, string instanceId)
        {
            var status = await GrowthApi.StatusAsync(scope, generalId, instanceId);
            scope.Commit(() => Store.SetStatus(status));
            return status;
        }

        private async Task<GrowthSnapshot> RefreshItemsPageAsync(RoleOperationGate.Scope scope, long after)
        {
            var page = await GrowthApi.ItemsAsync(scope, after);
            scope.Commit(() => Store.SetPage(page, after > 0));
            return Store.Snapshot;
        }
    }
}
