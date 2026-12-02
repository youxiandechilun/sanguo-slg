using System;
using System.Collections.Generic;
using Sanguo.Domains.Shared;

namespace Sanguo.Domains.Account
{
    public sealed class AccountSnapshot
    {
        internal AccountSnapshot(IReadOnlyList<ServerEntry> servers, IReadOnlyList<RoleCard> roles,
            AccountSession session = null, AccountStatus status = null, AccountMutation lastMutation = null,
            bool requiresRefresh = false)
        {
            Servers = servers;
            Roles = roles;
            Session = session;
            Status = status;
            LastMutation = lastMutation;
            RequiresRefresh = requiresRefresh;
        }

        public IReadOnlyList<ServerEntry> Servers { get; }
        public IReadOnlyList<RoleCard> Roles { get; }
        public AccountSession Session { get; }
        public AccountStatus Status { get; }
        public AccountMutation LastMutation { get; }
        public bool RequiresRefresh { get; }
    }

    public sealed class AccountStore
    {
        public AccountSnapshot Snapshot { get; private set; } =
            new AccountSnapshot(Array.Empty<ServerEntry>(), Array.Empty<RoleCard>());

        public event Action<AccountSnapshot> Changed;

        internal void SetLogin(AccountLogin login) =>
            Set(new AccountSnapshot(login.Servers, login.Roles, Snapshot.Session, Snapshot.Status,
                Snapshot.LastMutation, Snapshot.RequiresRefresh));

        internal void UpsertRole(RoleCard role)
        {
            var cards = new List<RoleCard>(Snapshot.Roles);
            var index = cards.FindIndex(card => card.OriginServerId == role.OriginServerId);
            if (index < 0) cards.Add(role);
            else cards[index] = role;
            Set(new AccountSnapshot(Snapshot.Servers, DomainCollections.FreezeList(cards), Snapshot.Session,
                Snapshot.Status, Snapshot.LastMutation, Snapshot.RequiresRefresh));
        }

        internal void SetSession(AccountSession session) =>
            Set(new AccountSnapshot(Snapshot.Servers, Snapshot.Roles, session));

        internal void SetStatus(AccountStatus status) =>
            Set(new AccountSnapshot(Snapshot.Servers, Snapshot.Roles, Snapshot.Session, status, Snapshot.LastMutation));

        internal void SetMutation(AccountMutation mutation) =>
            Set(new AccountSnapshot(Snapshot.Servers, Snapshot.Roles, Snapshot.Session, Snapshot.Status, mutation, true));

        private void Set(AccountSnapshot snapshot)
        {
            Snapshot = snapshot;
            Changed?.Invoke(snapshot);
        }
    }
}
