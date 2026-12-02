using System.Threading;
using System.Threading.Tasks;
using Sanguo.Domains.Shared;
using Sanguo.Network;

namespace Sanguo.Domains.Mail
{
    public sealed class MailService
    {
        private readonly RoleOperationGate _gate;

        public MailService(GameHttpClient http) => _gate = new RoleOperationGate(http);

        public MailStore Store { get; } = new MailStore();
        public void ResetRole() => _gate.Reset(Store.Reset);

        public Task<MailSnapshot> RefreshAsync(CancellationToken cancellationToken = default) =>
            _gate.RunAsync(scope => RefreshPageAsync(scope, 0), cancellationToken);

        public Task<MailSnapshot> LoadMoreAsync(CancellationToken cancellationToken = default) =>
            _gate.RunAsync(scope =>
            {
                var snapshot = Store.Snapshot;
                return snapshot.Next == 0
                    ? Task.FromResult(snapshot)
                    : RefreshPageAsync(scope, snapshot.Next);
            }, cancellationToken);

        public Task<MailLetter> ClaimAsync(long mailId, CancellationToken cancellationToken = default) =>
            _gate.RunAsync(async scope =>
            {
                var letter = await MailApi.ClaimAsync(scope, mailId);
                scope.Commit(() => Store.Upsert(letter));
                return letter;
            }, cancellationToken);

        private async Task<MailSnapshot> RefreshPageAsync(RoleOperationGate.Scope scope, long before)
        {
            var page = await MailApi.ListAsync(scope, before);
            scope.Commit(() => Store.SetPage(page, before > 0));
            return Store.Snapshot;
        }
    }
}
