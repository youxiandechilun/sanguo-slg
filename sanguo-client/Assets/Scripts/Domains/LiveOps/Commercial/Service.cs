using System;
using System.Collections.ObjectModel;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.Domains.Shared;
using Sanguo.Network;

namespace Sanguo.Domains.LiveOps.Commercial
{
    public sealed class CommercialService
    {
        private const string Route = "liveops.commercial";

        private readonly GameHttpClient http;
        private readonly RoleOperationGate operations;

        public CommercialService(GameHttpClient http)
        {
            this.http = http ?? throw new ArgumentNullException(nameof(http));
            operations = new RoleOperationGate(http);
        }

        public CommercialStore Store { get; } = new CommercialStore();

        public string NewRequestId() => http.NewRequestId();

        public void Reset() => operations.Reset(Store.Clear);

        public Task<ReadOnlyCollection<CommercialProduct>> ProductsAsync(CancellationToken cancellationToken = default) =>
            Send<ReadOnlyCollection<CommercialProduct>>(new CommercialCommand("products"),
                (snapshot, data) => snapshot.Products = data, cancellationToken, Empty<CommercialProduct>.List);

        public Task<CommercialStatus> StatusAsync(CancellationToken cancellationToken = default) =>
            Send<CommercialStatus>(new CommercialCommand("status"), (snapshot, data) =>
            {
                snapshot.Status = data;
                snapshot.StatusNeedsRefresh = false;
            }, cancellationToken);

        public Task<ReadOnlyCollection<CommercialShop>> ShopAsync(string shopId = null,
            CancellationToken cancellationToken = default)
        {
            var key = CommercialCommand.ValidateKey(shopId, nameof(shopId), true);
            return Send<ReadOnlyCollection<CommercialShop>>(new CommercialCommand("shop", key: key), (snapshot, data) =>
            {
                snapshot.Shops = data;
                snapshot.ShopFilter = key;
                snapshot.ShopsNeedRefresh = false;
            }, cancellationToken, Empty<CommercialShop>.List);
        }

        public Task<ReadOnlyCollection<CommercialRanking>> RankingAsync(string boardOrPeriod = null,
            CancellationToken cancellationToken = default)
        {
            var key = CommercialCommand.ValidateKey(boardOrPeriod, nameof(boardOrPeriod), true);
            return Send<ReadOnlyCollection<CommercialRanking>>(new CommercialCommand("ranking", key: key), (snapshot, data) =>
            {
                snapshot.Rankings = data;
                snapshot.RankingFilter = key;
            }, cancellationToken, Empty<CommercialRanking>.List);
        }

        public Task<CommercialShopPurchase> ShopBuyAsync(string offerId, long count, string requestId = null,
            CancellationToken cancellationToken = default)
        {
            CommercialCommand.ValidateKey(offerId, nameof(offerId), false);
            RequirePositive(count, nameof(count));
            var id = ResolveRequestId(requestId);
            var command = new CommercialCommand("shop_buy", offerId, id, count: count);

            // A retried operation can return an older receipt. Query the shelf for currently available quantity.
            return Send<CommercialShopPurchase>(command, (snapshot, result) =>
            {
                snapshot.LastPurchase = new CommercialPurchaseReceipt(offerId, count, id, result);
                snapshot.ShopsNeedRefresh = true;
            }, cancellationToken);
        }

        public Task<ReadOnlyCollection<AssetAmount>> ClaimVipAsync(int tier, string requestId = null,
            CancellationToken cancellationToken = default)
        {
            RequirePositive(tier, nameof(tier));
            return Claim(CommercialClaimKind.Vip, requestId, cancellationToken, tier: tier);
        }

        public Task<ReadOnlyCollection<AssetAmount>> ClaimFirstRechargeAsync(int tier, string requestId = null,
            CancellationToken cancellationToken = default)
        {
            RequirePositive(tier, nameof(tier));
            return Claim(CommercialClaimKind.FirstRecharge, requestId, cancellationToken, tier: tier);
        }

        public Task<ReadOnlyCollection<AssetAmount>> ClaimFirstRechargeDayAsync(int tier, int day, string requestId = null,
            CancellationToken cancellationToken = default)
        {
            RequirePositive(tier, nameof(tier));
            RequirePositive(day, nameof(day));
            return Claim(CommercialClaimKind.FirstRechargeDay, requestId, cancellationToken, tier: tier, day: day);
        }

        public Task<ReadOnlyCollection<AssetAmount>> ClaimCardAsync(CommercialCard card, string requestId = null,
            CancellationToken cancellationToken = default) =>
            Claim(CommercialClaimKind.MonthlyCard, requestId, cancellationToken, key: CommercialCommand.CardKey(card));

        public Task<ReadOnlyCollection<AssetAmount>> ClaimFundAsync(int accountLevel, string requestId = null,
            CancellationToken cancellationToken = default)
        {
            RequirePositive(accountLevel, nameof(accountLevel));
            return Claim(CommercialClaimKind.GrowthFund, requestId, cancellationToken, tier: accountLevel);
        }

        public Task<ReadOnlyCollection<AssetAmount>> ClaimPassAsync(CommercialPassTrack track, int tier, string requestId = null,
            CancellationToken cancellationToken = default)
        {
            RequirePositive(tier, nameof(tier));
            return Claim(CommercialClaimKind.SeasonPass, requestId, cancellationToken,
                key: CommercialCommand.PassTrackKey(track), tier: tier);
        }

        public Task<ReadOnlyCollection<AssetAmount>> ClaimConsecutiveAsync(CommercialConsecutiveReward reward,
            string requestId = null, CancellationToken cancellationToken = default) =>
            Claim(CommercialClaimKind.Consecutive, requestId, cancellationToken, key: CommercialCommand.ConsecutiveKey(reward));

        private Task<ReadOnlyCollection<AssetAmount>> Claim(CommercialClaimKind kind, string requestId, CancellationToken ct,
            string key = null, int? tier = null, int? day = null)
        {
            var command = new CommercialCommand("claim", key, ResolveRequestId(requestId),
                CommercialCommand.ClaimKey(kind), tier, day);
            return Send<ReadOnlyCollection<AssetAmount>>(command, (snapshot, result) =>
            {
                snapshot.LastClaim = new CommercialClaimReceipt(kind, command, result);
                snapshot.StatusNeedsRefresh = true;
            }, ct, Empty<AssetAmount>.List);
        }

        private Task<T> Send<T>(CommercialCommand command, Action<CommercialSnapshot, T> update,
            CancellationToken ct, T ifNull = null) where T : class =>
            operations.RunAsync(async scope =>
            {
                var result = await scope.PostAsync<T>(Route, command) ?? ifNull;
                if (result == null)
                    throw new GameApiException(200, 0, "商业化响应缺少数据。", Route, command.RequestId);

                scope.Commit(() => Store.Update(snapshot => update(snapshot, result)));
                return result;
            }, ct);

        private string ResolveRequestId(string requestId)
        {
            if (requestId == null)
                return NewRequestId();
            CommercialCommand.ValidateRequestId(requestId);
            return requestId;
        }

        private static void RequirePositive(long value, string parameter)
        {
            if (value <= 0)
                throw new ArgumentOutOfRangeException(parameter);
        }
    }
}
