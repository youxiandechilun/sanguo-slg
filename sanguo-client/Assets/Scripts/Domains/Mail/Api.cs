using System.Threading.Tasks;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;
using Sanguo.Network;

namespace Sanguo.Domains.Mail
{
    internal static class MailApi
    {
        public static Task<MailPage> ListAsync(RoleOperationGate.Scope scope, long before) =>
            scope.PostAsync<MailPage>("mail.list", before == 0 ? (object)new { } : new MailCursor(before));

        public static Task<MailLetter> ClaimAsync(RoleOperationGate.Scope scope, long mailId) =>
            scope.PostAsync<MailLetter>("mail.claim", new ClaimRequest(mailId));

        private sealed class MailCursor
        {
            public MailCursor(long before) => Before = before;

            [JsonProperty("before"), JsonConverter(typeof(Int64StringConverter))]
            public long Before { get; }
        }

        private sealed class ClaimRequest
        {
            public ClaimRequest(long mailId) => MailId = mailId;

            [JsonProperty("mail_id"), JsonConverter(typeof(Int64StringConverter))]
            public long MailId { get; }
        }
    }
}
