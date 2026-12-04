using System;
using System.Globalization;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;
using Sanguo.Network;

namespace Sanguo.Domains.Inventory
{
    public sealed class InventoryService
    {
        private readonly GameHttpClient _http;
        private readonly RoleOperationGate _gate;

        public InventoryService(GameHttpClient http)
        {
            _http = http;
            _gate = new RoleOperationGate(http);
        }

        public InventoryStore Store { get; } = new InventoryStore();
        public void ResetRole() => _gate.Reset(Store.Reset);

        public Task<InventorySnapshot> RefreshAsync(CancellationToken cancellationToken = default) =>
            _gate.RunAsync(scope => RefreshPageAsync(scope, 0), cancellationToken);

        public Task<InventorySnapshot> LoadMoreOverflowAsync(CancellationToken cancellationToken = default) =>
            _gate.RunAsync(scope =>
            {
                var snapshot = Store.Snapshot;
                if (snapshot.RequiresRefresh) return RefreshPageAsync(scope, 0);
                return snapshot.NextOverflow == 0
                    ? Task.FromResult(snapshot)
                    : RefreshPageAsync(scope, snapshot.NextOverflow);
            }, cancellationToken);

        public Task<InventorySnapshot> OpenAsync(string itemId, long quantity, string choice = null,
            string requestId = null, CancellationToken cancellationToken = default) =>
            ApplyAsync((scope, id) => InventoryApi.OpenAsync(scope, id, itemId, quantity, choice), requestId, cancellationToken);

        public Task<InventorySnapshot> ExchangeAsync(string from, string to, long quantity, string requestId = null,
            CancellationToken cancellationToken = default) =>
            ApplyAsync((scope, id) => InventoryApi.ExchangeAsync(scope, id, from, to, quantity), requestId, cancellationToken);

        public Task<InventorySnapshot> SalvageAsync(string itemId, long quantity, string requestId = null,
            CancellationToken cancellationToken = default) =>
            ApplyAsync((scope, id) => InventoryApi.SalvageAsync(scope, id, itemId, quantity), requestId, cancellationToken);

        public Task<EquipmentSalvageReceipt> SalvageInstanceAsync(string instanceId, string requestId = null,
            CancellationToken cancellationToken = default)
        {
            if (!long.TryParse(instanceId, NumberStyles.None, CultureInfo.InvariantCulture, out long parsed) || parsed <= 0)
                throw new ArgumentException("装备实例编号无效。", nameof(instanceId));

            string id = requestId ?? _http.NewRequestId();
            string canonicalInstance = parsed.ToString(CultureInfo.InvariantCulture);
            return _gate.RunAsync(async scope =>
            {
                var receipt = await InventoryApi.SalvageInstanceAsync(scope, id, canonicalInstance);
                if (receipt?.RequestId != id || receipt.InstanceId != canonicalInstance)
                    throw new JsonSerializationException("熔炼响应缺少与请求匹配的实例回执。");
                scope.Commit(Store.Invalidate);
                await RefreshPageAsync(scope, 0);
                return receipt;
            }, cancellationToken);
        }

        public Task<InventorySnapshot> ClaimOverflowAsync(long parcelId, string requestId = null,
            CancellationToken cancellationToken = default) =>
            ApplyAsync((scope, id) => InventoryApi.ClaimOverflowAsync(scope, id, parcelId), requestId, cancellationToken);

        private async Task<InventorySnapshot> RefreshPageAsync(RoleOperationGate.Scope scope, long after)
        {
            var page = await InventoryApi.ListAsync(scope, after);
            scope.Commit(() => Store.SetPage(page, after > 0));
            return Store.Snapshot;
        }

        private Task<InventorySnapshot> ApplyAsync(Func<RoleOperationGate.Scope, string, Task<object>> request,
            string requestId, CancellationToken ct)
        {
            var id = requestId ?? _http.NewRequestId();
            return _gate.RunAsync(async scope =>
            {
                await request(scope, id);
                scope.Commit(Store.Invalidate);
                return await RefreshPageAsync(scope, 0);
            }, ct);
        }
    }
}
