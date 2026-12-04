using System;
using System.Collections.Generic;
using System.Collections.ObjectModel;
using Newtonsoft.Json.Linq;

namespace Sanguo.Config
{
    public sealed class DailyDungeonConfig
    {
        internal DailyDungeonConfig(JToken row)
        {
            Id = (string)row["id"];
            Name = (string)row["name"];
            EncounterId = (string)row["encounter_id"];
            UnlockAccountLevel = (int)row["unlock_acc_lv"];
            UnlockDay = (int)row["unlock_day"];
        }

        public string Id { get; }
        public string Name { get; }
        public string EncounterId { get; }
        public int UnlockAccountLevel { get; }
        public int UnlockDay { get; }
    }

    public sealed class PveConfig
    {
        private readonly JToken _demonBoss;
        private readonly JToken _bagua;

        internal PveConfig(JToken row)
        {
            var daily = new Dictionary<string, DailyDungeonConfig>(StringComparer.Ordinal);
            foreach (var item in row["daily_dungeons"])
            {
                var dungeon = new DailyDungeonConfig(item);
                daily.Add(dungeon.Id, dungeon);
            }
            DailyDungeons = new ReadOnlyDictionary<string, DailyDungeonConfig>(daily);
            DailyTiers = ((JArray)row["daily_dungeon_tiers"]).Count;
            var main = row["main_campaign"];
            CampaignStaminaCost = (int)main["stamina_per_stage"];
            CampaignFirstClearStaminaCost = (int)main["first_clear_stamina"];
            CampaignTutorialStage = (int)main["tutorial_loan"]["stage_id"];
            var tower = row["tower"];
            TowerMaxFloors = (int)tower["max_floors"];
            TowerBasePower = (long)tower["base_power"];
            TowerPowerGrowth = (double)tower["growth_per_floor"];
            TowerBossInterval = (int)tower["boss_interval"];
            _demonBoss = row["demon_boss"];
            _bagua = row["bagua_maze"];
            DemonUnlockLevel = (int)_demonBoss["unlock_acc_lv"];
            DemonUnlockDay = (int)_demonBoss["unlock_day"];
            BaguaUnlockLevel = (int)_bagua["unlock_acc_lv"];
            BaguaUnlockDay = (int)_bagua["unlock_day"];
            BaguaFloors = (int)_bagua["total_floors"];
            StaminaRecoveryInterval = TimeSpan.FromMinutes((int)row["stamina"]["regen_minutes_per_point"]);
            StaminaPurchaseAmount = (int)row["stamina"]["buy_amount"];
        }

        public IReadOnlyDictionary<string, DailyDungeonConfig> DailyDungeons { get; }
        public int DailyTiers { get; }
        public int CampaignStaminaCost { get; }
        public int CampaignFirstClearStaminaCost { get; }
        public int CampaignTutorialStage { get; }
        public int TowerMaxFloors { get; }
        public long TowerBasePower { get; }
        public double TowerPowerGrowth { get; }
        public int TowerBossInterval { get; }
        public int DemonUnlockLevel { get; }
        public int DemonUnlockDay { get; }
        public int BaguaUnlockLevel { get; }
        public int BaguaUnlockDay { get; }
        public int BaguaFloors { get; }
        public TimeSpan StaminaRecoveryInterval { get; }
        public int StaminaPurchaseAmount { get; }
        public JToken GetDemonBossTable() => _demonBoss.DeepClone();
        public JToken GetBaguaTable() => _bagua.DeepClone();
    }
}
