using System;
using System.Collections.Generic;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;

namespace Sanguo.Domains.Account
{
    [JsonObject(MemberSerialization.OptIn)]
    public class ServerEntry
    {
        [JsonProperty("server_id")]
        public long ServerId { get; private set; }

        [JsonProperty("name")]
        public string Name { get; private set; }

        [JsonProperty("status")]
        public int Status { get; private set; }

        [JsonProperty("opened_at")]
        public DateTimeOffset OpenedAt { get; private set; }

        [JsonProperty("target_server_id")]
        public long? TargetServerId { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class RoleCard
    {
        [JsonProperty("server_id")]
        public long ServerId { get; private set; }

        [JsonProperty("origin_server_id")]
        public long OriginServerId { get; private set; }

        [JsonProperty("role_id")]
        public long RoleId { get; private set; }

        [JsonProperty("nickname")]
        public string Nickname { get; private set; }

        [JsonProperty("avatar")]
        public string Avatar { get; private set; }

        [JsonProperty("level")]
        public int Level { get; private set; }

        [JsonProperty("archived")]
        public bool Archived { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class AccountLogin
    {
        private IReadOnlyList<ServerEntry> _servers = Array.Empty<ServerEntry>();

        [JsonProperty("servers")]
        public IReadOnlyList<ServerEntry> Servers
        {
            get => _servers;
            private set => _servers = DomainCollections.FreezeList(value);
        }

        private IReadOnlyList<RoleCard> _roles = Array.Empty<RoleCard>();

        [JsonProperty("roles")]
        public IReadOnlyList<RoleCard> Roles
        {
            get => _roles;
            private set => _roles = DomainCollections.FreezeList(value);
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class PasswordAccountLogin : AccountLogin
    {
        [JsonProperty("account")]
        public string Account { get; private set; }

        [JsonProperty("credential")]
        public string Credential { get; private set; }

        [JsonProperty("expires_at")]
        public DateTimeOffset ExpiresAt { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class AccountStatus : RoleCard
    {
        [JsonProperty("account_exp")]
        public long AccountExperience { get; private set; }

        [JsonProperty("next_level_at")]
        public long? NextLevelAt { get; private set; }

        [JsonProperty("main_clears")]
        public int MainClears { get; private set; }

        [JsonProperty("vip_level")]
        public int VipLevel { get; private set; }

        [JsonProperty("stamina")]
        public long Stamina { get; private set; }

        [JsonProperty("stamina_cap")]
        public long StaminaCap { get; private set; }

        [JsonProperty("next_stamina_at")]
        public DateTimeOffset? NextStaminaAt { get; private set; }

        [JsonProperty("stamina_buys")]
        public int StaminaBuys { get; private set; }

        [JsonProperty("stamina_buy_limit")]
        public int StaminaBuyLimit { get; private set; }

        [JsonProperty("next_stamina_buy_gold")]
        public long? NextStaminaBuyGold { get; private set; }

        private IReadOnlyList<StaminaMeal> _meals = Array.Empty<StaminaMeal>();

        [JsonProperty("meals")]
        public IReadOnlyList<StaminaMeal> Meals
        {
            get => _meals;
            private set => _meals = DomainCollections.FreezeList(value);
        }

        private IReadOnlyList<HomeBuilding> _home = Array.Empty<HomeBuilding>();

        [JsonProperty("home")]
        public IReadOnlyList<HomeBuilding> Home
        {
            get => _home;
            private set => _home = DomainCollections.FreezeList(value);
        }

        [JsonProperty("tutorial")]
        public TutorialProgress Tutorial { get; private set; } = new TutorialProgress();

        [JsonProperty("opening_offer")]
        public bool OpeningOffer { get; private set; }


        public bool IsBuildingUnlocked(string id)
        {
            for (var i = 0; i < Home.Count; i++)
                if (Home[i].Id == id) return Home[i].Unlocked;
            return false;
        }

        public bool IsDestinationUnlocked(string buildingId, string destinationId)
        {
            for (var i = 0; i < Home.Count; i++)
            {
                var building = Home[i];
                if (building.Id != buildingId) continue;
                for (var j = 0; j < building.Destinations.Count; j++)
                    if (building.Destinations[j].Id == destinationId) return building.Destinations[j].Unlocked;
                return false;
            }
            return false;
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class AccountMutation
    {
        [JsonProperty("level")]
        public int Level { get; private set; }

        [JsonProperty("account_exp")]
        public long AccountExperience { get; private set; }

        [JsonProperty("main_clears")]
        public int MainClears { get; private set; }

        [JsonProperty("stamina")]
        public long Stamina { get; private set; }

        [JsonProperty("stamina_buys")]
        public int StaminaBuys { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class StaminaMeal
    {
        [JsonProperty("meal")]
        public int Meal { get; private set; }

        [JsonProperty("starts_at")]
        public DateTimeOffset StartsAt { get; private set; }

        [JsonProperty("ends_at")]
        public DateTimeOffset EndsAt { get; private set; }

        [JsonProperty("quantity")]
        public long Quantity { get; private set; }

        [JsonProperty("claimed")]
        public bool Claimed { get; private set; }

        [JsonProperty("available")]
        public bool Available { get; private set; }


        public bool CanClaimAt(long unixMilliseconds) =>
            !Claimed && unixMilliseconds >= StartsAt.ToUnixTimeMilliseconds() &&
            unixMilliseconds < EndsAt.ToUnixTimeMilliseconds();
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class HomeBuilding
    {
        [JsonProperty("id")]
        public string Id { get; private set; }

        [JsonProperty("name")]
        public string Name { get; private set; }

        [JsonProperty("unlocked")]
        public bool Unlocked { get; private set; }

        private IReadOnlyList<HomeDestination> _destinations = Array.Empty<HomeDestination>();

        [JsonProperty("destinations")]
        public IReadOnlyList<HomeDestination> Destinations
        {
            get => _destinations;
            private set => _destinations = DomainCollections.FreezeList(value);
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class HomeDestination
    {
        [JsonProperty("id")]
        public string Id { get; private set; }

        [JsonProperty("unlocked")]
        public bool Unlocked { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class TutorialProgress
    {
        [JsonProperty("step")]
        public string Step { get; private set; }

        [JsonProperty("available")]
        public bool Available { get; private set; }
    }

    public sealed class AccountSession
    {
        internal AccountSession(RoleCard role, DateTimeOffset expiresAt)
        {
            Role = role;
            ExpiresAt = expiresAt;
        }

        public RoleCard Role { get; }
        public DateTimeOffset ExpiresAt { get; }
    }

    public readonly struct StaminaReading
    {
        public StaminaReading(long points, long cap, long remainingMilliseconds, double progress)
        {
            Points = points;
            Cap = cap;
            RemainingMilliseconds = remainingMilliseconds;
            Progress = progress;
        }

        public long Points { get; }
        public long Cap { get; }
        public long RemainingMilliseconds { get; }
        public double Progress { get; }
    }
}
