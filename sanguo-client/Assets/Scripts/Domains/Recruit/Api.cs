using System;
using System.Threading.Tasks;
using Sanguo.Domains.Shared;

namespace Sanguo.Domains.Recruit
{
    internal static class RecruitApi
    {
        public static Task<DrawReceipt> DrawAsync(RoleOperationGate.Scope scope, string requestId, RecruitHall hall,
            int drawCount, RecruitPayment payment, RecruitTutorial tutorial)
        {
            var hallId = hall switch
            {
                RecruitHall.Normal => "normal_recruit",
                RecruitHall.Advanced => "advanced_recruit",
                _ => throw new ArgumentOutOfRangeException(nameof(hall))
            };
            var paymentMethod = payment switch
            {
                RecruitPayment.Token => "token",
                RecruitPayment.Copper => "copper",
                RecruitPayment.Gold => "gold",
                RecruitPayment.Free => "free",
                _ => throw new ArgumentOutOfRangeException(nameof(payment))
            };
            var trigger = tutorial switch
            {
                RecruitTutorial.None => null,
                RecruitTutorial.FreeFirstSingle => "free_first_single",
                RecruitTutorial.FirstGuidedTen => "first_guided_ten",
                _ => throw new ArgumentOutOfRangeException(nameof(tutorial))
            };
            object body = trigger == null
                ? (object)new { request_id = requestId, hall_id = hallId, draw_count = drawCount, payment_method = paymentMethod }
                : new { request_id = requestId, hall_id = hallId, draw_count = drawCount, payment_method = paymentMethod, tutorial_trigger = trigger };
            return scope.PostAsync<DrawReceipt>("recruit.draw", body);
        }

        public static Task<SynthesisReceipt> SynthesizeAsync(RoleOperationGate.Scope scope, string requestId, int generalId) =>
            scope.PostAsync<SynthesisReceipt>("recruit.synthesize", new { request_id = requestId, general_id = generalId });
    }
}
