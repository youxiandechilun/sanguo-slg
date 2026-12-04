using System;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.Domains.Shared;
using Sanguo.Network;

namespace Sanguo.Domains.Recruit
{
    public sealed class RecruitService
    {
        private readonly GameHttpClient _http;
        private readonly RoleOperationGate _gate;

        public RecruitService(GameHttpClient http)
        {
            _http = http;
            _gate = new RoleOperationGate(http);
        }

        public RecruitStore Store { get; } = new RecruitStore();
        public void ResetRole() => _gate.Reset(Store.Reset);

        public Task<RecruitStatus> GetStatusAsync(CancellationToken cancellationToken = default) =>
            _gate.RunAsync(scope => scope.PostAsync<RecruitStatus>("recruit.status", new { }), cancellationToken);

        public Task<DrawReceipt> DrawAsync(RecruitHall hall, int drawCount, RecruitPayment payment,
            RecruitTutorial tutorial = RecruitTutorial.None, string requestId = null,
            CancellationToken cancellationToken = default)
        {
            if (!IsValidDraw(hall, drawCount, payment, tutorial))
                throw new ArgumentException("招募方式、次数与引导触发条件不匹配。");

            var id = requestId ?? _http.NewRequestId();
            return _gate.RunAsync(async scope =>
            {
                var receipt = await RecruitApi.DrawAsync(scope, id, hall, drawCount, payment, tutorial);
                scope.Commit(() => Store.SetDraw(hall, receipt));
                return receipt;
            }, cancellationToken);
        }

        public Task<SynthesisReceipt> SynthesizeAsync(int generalId, string requestId = null,
            CancellationToken cancellationToken = default)
        {
            var id = requestId ?? _http.NewRequestId();
            return _gate.RunAsync(async scope =>
            {
                var receipt = await RecruitApi.SynthesizeAsync(scope, id, generalId);
                scope.Commit(() => Store.SetSynthesis(receipt));
                return receipt;
            }, cancellationToken);
        }

        private static bool IsValidDraw(RecruitHall hall, int count, RecruitPayment payment, RecruitTutorial tutorial)
        {
            if (count != 1 && count != 10) return false;
            return tutorial switch
            {
                RecruitTutorial.FreeFirstSingle => hall == RecruitHall.Normal && count == 1 && payment == RecruitPayment.Free,
                RecruitTutorial.FirstGuidedTen => hall == RecruitHall.Normal && count == 10 && payment == RecruitPayment.Token,
                RecruitTutorial.None when hall == RecruitHall.Normal => payment == RecruitPayment.Token || payment == RecruitPayment.Copper,
                RecruitTutorial.None when hall == RecruitHall.Advanced => payment == RecruitPayment.Token || payment == RecruitPayment.Gold,
                _ => false
            };
        }
    }
}
