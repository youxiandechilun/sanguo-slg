using System;
using System.Collections.Generic;
using System.IO;
using Newtonsoft.Json.Linq;
using Sanguo.Config;
using UnityEngine;

namespace Sanguo.UI
{
    public enum GeneralTroopFilter
    {
        All,
        Spear,
        Shield,
        Cavalry,
        Archer
    }

    public sealed class GeneralRecord
    {
        public int Id;
        public string DisplayName;
        public string Faction;
        public string Quality;
        public string QualityLabel;
        public int Aptitude;
        public string Troop;
        public int MaxLevel;
        public int MaxCultivation;
        public int BaseHp;
        public int BaseAtk;
        public int BaseDef;
        public int BaseSpd;
        public string PassiveName;
        public string UltName;
        public float UltRatioLv1;
        public float UltRatioMax;
        public string WeaponName;

        // 运行时养成状态（v3.7: 四件套/灵玉/神器/将印均为武将天生自带，最高 36 阶 × 10 级 = 360 级，每满 10 级演进一阶外观；仅锦囊收集装卸）
        public const int InnateMaxStage = 36;
        public const int InnateLevelsPerStage = 10;
        public const int InnateMaxLevel = InnateMaxStage * InnateLevelsPerStage; // 360

        public int Level;
        public int PotentialLevel = 12; // 资质潜力 0..20
        public int DivineRank = 4;      // 神将突破 0..18
        public int Cultivation;         // 觉醒阶 0..15
        public int PassiveLevel = 8;    // 被动技能 1..15
        public int UltimateLevel = 8;   // 专属大招 1..15
        public int WeaponLevel;         // 自带神器/专武 0..360（36 阶 × 10 级）
        public int SealRank = 175;      // 自带将印兵符 1..360（36 阶 × 10 级）
        public string SealKind = "tiger"; // vajra / tiger / jade
        public string EquipQuality = "purple"; // 7 档套装品质共鸣
        public int EquipEnhance = 178;  // 兼容旧字段：同步映射武器强化
        public int[] GearEnhance = new[] { 178, 175, 175, 174 }; // 武器/头盔/铠甲/战靴 0..360
        public int[] GearRefine = new[] { 120, 115, 115, 110 };  // 精炼 0..360
        public int GemAverageLevel = 176; // 自带灵玉槽等级 1..360（36 阶 × 10 级）
        public string GemStream = "赤玉-主攻";
        public int[] TalentBranchLv = new[] { 10, 6, 4 }; // 破军 / 铁壁 / 奇谋 (每支最高 25)
        public int EquippedStratagemId; // 唯一可收集与自由装卸的自由锦囊 ID（0 表示未装配）
        public string EquippedStratagemName = "未装配";
        public int StarLevel;   // 本体碎片升星 1..5
        public int OwnedShards; // 当前持有本体碎片
        public bool Deployed;

        public static (int Stage, int SubLevel) ToStageSub(int totalLevel)
        {
            if (totalLevel <= 0) return (1, 0);
            int c = Mathf.Clamp(totalLevel, 1, InnateMaxLevel);
            return ((c - 1) / InnateLevelsPerStage + 1, (c - 1) % InnateLevelsPerStage + 1);
        }

        public static string RealmName(int stage) => stage <= 5 ? "凡铁"
            : stage <= 10 ? "精钢"
            : stage <= 15 ? "玄铁"
            : stage <= 20 ? "紫金"
            : stage <= 26 ? "炎阳"
            : stage <= 31 ? "赤霄"
            : "乾坤";

        public static string FormatInnateStage(int totalLevel, string noun)
        {
            var (stage, sub) = ToStageSub(totalLevel);
            return $"{stage}阶 {sub}级 - {RealmName(stage)}{noun}";
        }

        public static string FormatStageShort(int totalLevel)
        {
            var (stage, sub) = ToStageSub(totalLevel);
            return $"{stage}阶 {sub}级";
        }

        public string EquipmentAppearanceName => FormatInnateStage(GearEnhance != null && GearEnhance.Length > 0 ? GearEnhance[0] : EquipEnhance, "战装");
        public string WeaponAppearanceName => FormatInnateStage(WeaponLevel, "神兵");
        public string GemAppearanceName => FormatInnateStage(GemAverageLevel, "灵玉");
        public string SealAppearanceName => FormatInnateStage(SealRank, "将印");

        public int ShardsForNextStar => StarLevel switch
        {
            1 => 30,
            2 => 60,
            3 => 100,
            4 => 150,
            _ => 200
        };

        public bool CanStarUp => StarLevel < 5 && OwnedShards >= ShardsForNextStar;

        public string TroopShortGlyph => Troop switch
        {
            "spear" => "枪",
            "shield" => "盾",
            "cav" => "骑",
            "archer" => "弓",
            _ => "步"
        };

        public int QualityRank => Quality switch
        {
            "gold" => 6,
            "red" => 5,
            "purple" => 4,
            "blue" => 3,
            "green" => 2,
            _ => 1
        };

        public string TroopLabel => Troop switch
        {
            "spear" => "枪兵",
            "shield" => "盾兵",
            "cav" => "骑兵",
            "archer" => "弓兵",
            _ => "步兵"
        };

        public string FactionLabel => Faction switch
        {
            "wei" => "魏",
            "shu" => "蜀",
            "wu" => "吴",
            "qun" => "群",
            _ => "汉"
        };

        public int CurrentHp => ComputeStat(BaseHp, HpStepPerLevel);
        public int CurrentAtk => ComputeStat(BaseAtk, AtkStepPerLevel);
        public int CurrentDef => ComputeStat(BaseDef, DefStepPerLevel);
        public int CurrentSpd => Mathf.RoundToInt((BaseSpd + (Level - 1) * SpdStepPerLevel) * (1f + Cultivation * 0.015f));

        public long CombatPower =>
            CurrentHp * 2L + CurrentAtk * 12L + CurrentDef * 10L + CurrentSpd * 18L + WeaponLevel * 3200L + Cultivation * 8500L;

        public long NextLevelCopperCost => 1200L + (long)Level * 380L * QualityRank;
        public long NextCultivationCopperCost => 18000L + (long)(Cultivation + 1) * 14500L * QualityRank;
        public long NextWeaponCopperCost => 9500L + (long)(WeaponLevel + 1) * 8200L * QualityRank;

        private float HpStepPerLevel => Quality switch
        {
            "gold" => 1120f,
            "red" => 880f,
            "purple" => 620f,
            "blue" => 413f,
            "green" => 270f,
            _ => 146f
        };

        private float AtkStepPerLevel => Quality switch
        {
            "gold" => 228f,
            "red" => 176f,
            "purple" => 124f,
            "blue" => 83f,
            "green" => 54f,
            _ => 29f
        };

        private float DefStepPerLevel => Quality switch
        {
            "gold" => 114f,
            "red" => 88f,
            "purple" => 62f,
            "blue" => 41f,
            "green" => 27f,
            _ => 15f
        };

        private float SpdStepPerLevel => Quality switch
        {
            "gold" => 2.1f,
            "red" => 1.7f,
            "purple" => 1.3f,
            "blue" => 1.0f,
            "green" => 0.72f,
            _ => 0.55f
        };

        private int ComputeStat(int baseVal, float step)
        {
            float cultMul = 1f + Cultivation * (0.045f + QualityRank * 0.012f);
            float weaponMul = 1f + WeaponLevel * 0.035f;
            return Mathf.RoundToInt((baseVal + (Level - 1) * step) * cultMul * weaponMul);
        }
    }

    /// <summary>
    /// 280 位三国武将数据仓库：优先加载 Assets/Configs/generals.json，并支持按兵种筛选、升级、觉醒、神兵锻造与战力统计。
    /// </summary>
    public sealed class GeneralRosterRepository
    {
        private readonly List<GeneralRecord> _all = new List<GeneralRecord>(288);

        public IReadOnlyList<GeneralRecord> All => _all;
        public int Count => _all.Count;

        public static GeneralRosterRepository LoadFormal(ConfigRepository config)
        {
            if (config == null) throw new ArgumentNullException(nameof(config));
            var repo = new GeneralRosterRepository();
            repo.ParseRows((JArray)config.GetTable("generals"));
            repo.SortRoster();
            return repo;
        }

        public static GeneralRosterRepository LoadDefault(TextAsset optionalJson = null)
        {
            var repo = new GeneralRosterRepository();
            string rawJson = optionalJson != null ? optionalJson.text : TryReadGeneralsJsonFromDisk();
            if (!string.IsNullOrEmpty(rawJson))
            {
                repo.ParseFromJson(rawJson);
            }

            if (repo._all.Count == 0)
            {
                repo.SeedFallbackShowcase();
            }

            repo.SortRoster();
            return repo;
        }

        private static string TryReadGeneralsJsonFromDisk()
        {
            string editorPath = Path.Combine(Application.dataPath, "Configs", "generals.json");
            if (File.Exists(editorPath))
            {
                return File.ReadAllText(editorPath);
            }

            var res = Resources.Load<TextAsset>("Configs/generals");
            return res != null ? res.text : null;
        }

        public void ParseFromJson(string json) => ParseRows(JArray.Parse(json));

        private void ParseRows(JArray arr)
        {
            _all.Clear();
            int deployedCount = 0;

            for (int i = 0; i < arr.Count; i++)
            {
                var row = arr[i];
                string rawName = (string)row["name"] ?? "无名武将";
                // 避开 CityLabelsFont.ttf 缺失的 U+00B7 间隔号，防止出现方框
                string safeName = rawName.Replace('·', '-');
                string quality = (string)row["quality"] ?? "white";
                int maxLv = Math.Max(1, (int?)row["max_level"] ?? 200);
                int maxCult = Math.Max(1, (int?)row["max_cultivation"] ?? 15);

                int initLv = quality switch
                {
                    "gold" => 120,
                    "red" => 100,
                    "purple" => 75,
                    "blue" => 50,
                    "green" => 30,
                    _ => 15
                };
                int initCult = quality switch
                {
                    "gold" => 6,
                    "red" => 4,
                    "purple" => 2,
                    _ => 1
                };
                int initWeapon = quality switch
                {
                    "gold" => 4,
                    "red" => 3,
                    "purple" => 1,
                    _ => 0
                };

                bool deploy = false;
                int initStratId = 0;
                string initStratName = "未装配";
                if ((quality == "gold" || quality == "red") && deployedCount < 5)
                {
                    deploy = true;
                    deployedCount++;
                    if (deployedCount == 1) { initStratId = 101; initStratName = "先声夺人"; }
                    else if (deployedCount == 2) { initStratId = 102; initStratName = "轻骑劫粮"; }
                    else if (deployedCount == 3) { initStratId = 104; initStratName = "背水一战"; }
                    else if (deployedCount == 4) { initStratId = 105; initStratName = "以逸待劳"; }
                }

                string weapon = (string)row["weapon_name"];
                if (string.IsNullOrWhiteSpace(weapon))
                {
                    weapon = ((string)row["troop"]) switch
                    {
                        "spear" => "百炼长枪",
                        "shield" => "玄铁重盾",
                        "cav" => "破阵战戟",
                        "archer" => "雕翎强弓",
                        _ => "制式兵刃"
                    };
                }

                _all.Add(new GeneralRecord
                {
                    Id = (int)row["id"],
                    DisplayName = safeName,
                    Faction = (string)row["faction"] ?? "wei",
                    Quality = quality,
                    QualityLabel = (string)row["quality_label"] ?? "偏将",
                    Aptitude = (int?)row["aptitude"] ?? 6,
                    Troop = (string)row["troop"] ?? "spear",
                    MaxLevel = maxLv,
                    MaxCultivation = maxCult,
                    BaseHp = (int?)row["base_hp"] ?? 1000,
                    BaseAtk = (int?)row["base_atk"] ?? 200,
                    BaseDef = (int?)row["base_def"] ?? 100,
                    BaseSpd = (int?)row["base_spd"] ?? 100,
                    PassiveName = ((string)row["passive_name"] ?? "军阵守护").Replace('·', '-'),
                    UltName = ((string)row["ult_name"] ?? "破阵一击").Replace('·', '-'),
                    UltRatioLv1 = (float?)row["ult_ratio_lv1"] ?? 1.4f,
                    UltRatioMax = (float?)row["ult_ratio_max"] ?? 2.2f,
                    WeaponName = weapon.Replace('·', '-'),
                    Level = Math.Min(initLv, maxLv),
                    Cultivation = Math.Min(initCult, maxCult),
                    WeaponLevel = initWeapon,
                    StarLevel = quality switch
                    {
                        "gold" => 5,
                        "red" => 4,
                        "purple" => 3,
                        "blue" => 2,
                        _ => 1
                    },
                    OwnedShards = quality switch
                    {
                        "gold" => 200,
                        "red" => (i % 2 == 0) ? 160 : 85,
                        "purple" => (i % 3 == 0) ? 110 : 45,
                        _ => 20
                    },
                    EquippedStratagemId = initStratId,
                    EquippedStratagemName = initStratName,
                    Deployed = deploy
                });
            }
        }

        private void SeedFallbackShowcase()
        {
            _all.Add(new GeneralRecord
            {
                Id = 6101, DisplayName = "龙胆-赵云", Faction = "shu", Quality = "gold", QualityLabel = "至尊",
                Aptitude = 18, Troop = "spear", MaxLevel = 200, MaxCultivation = 15,
                BaseHp = 3200, BaseAtk = 1880, BaseDef = 960, BaseSpd = 165,
                PassiveName = "一身是胆", UltName = "七进七出", UltRatioLv1 = 2.1f, UltRatioMax = 3.2f,
                WeaponName = "龙胆亮银枪", Level = 120, Cultivation = 6, WeaponLevel = 4, Deployed = true
            });
            _all.Add(new GeneralRecord
            {
                Id = 5104, DisplayName = "短歌行-曹操", Faction = "wei", Quality = "red", QualityLabel = "无双",
                Aptitude = 16, Troop = "shield", MaxLevel = 200, MaxCultivation = 15,
                BaseHp = 3560, BaseAtk = 1020, BaseDef = 1320, BaseSpd = 142,
                PassiveName = "对酒当歌", UltName = "天下归心", UltRatioLv1 = 1.9f, UltRatioMax = 2.9f,
                WeaponName = "孟德新书", Level = 100, Cultivation = 4, WeaponLevel = 3, Deployed = true
            });
            _all.Add(new GeneralRecord
            {
                Id = 6401, DisplayName = "鬼神-吕布", Faction = "qun", Quality = "gold", QualityLabel = "至尊",
                Aptitude = 18, Troop = "cav", MaxLevel = 200, MaxCultivation = 15,
                BaseHp = 3100, BaseAtk = 2240, BaseDef = 880, BaseSpd = 172,
                PassiveName = "无双飞将", UltName = "天下无双", UltRatioLv1 = 2.3f, UltRatioMax = 3.5f,
                WeaponName = "方天画戟", Level = 120, Cultivation = 6, WeaponLevel = 4, Deployed = true
            });
            _all.Add(new GeneralRecord
            {
                Id = 5301, DisplayName = "江东-周瑜", Faction = "wu", Quality = "red", QualityLabel = "无双",
                Aptitude = 16, Troop = "archer", MaxLevel = 200, MaxCultivation = 15,
                BaseHp = 2680, BaseAtk = 2050, BaseDef = 780, BaseSpd = 158,
                PassiveName = "雄姿英发", UltName = "火烧赤壁", UltRatioLv1 = 2.0f, UltRatioMax = 3.1f,
                WeaponName = "焦尾古琴", Level = 100, Cultivation = 4, WeaponLevel = 3, Deployed = true
            });
        }

        public void SortRoster()
        {
            _all.Sort((a, b) =>
            {
                int dep = b.Deployed.CompareTo(a.Deployed);
                if (dep != 0) return dep;
                int q = b.QualityRank.CompareTo(a.QualityRank);
                if (q != 0) return q;
                int lv = b.Level.CompareTo(a.Level);
                if (lv != 0) return lv;
                return a.Id.CompareTo(b.Id);
            });
        }

        public GeneralRecord FindStratagemOwner(int stratagemId)
        {
            if (stratagemId <= 0) return null;
            for (int i = 0; i < _all.Count; i++)
            {
                if (_all[i].EquippedStratagemId == stratagemId) return _all[i];
            }
            return null;
        }

        public GeneralRecord EquipStratagemTransfer(GeneralRecord target, int stratagemId, string stratagemName)
        {
            if (target == null || stratagemId <= 0) return null;
            var prevOwner = FindStratagemOwner(stratagemId);
            if (prevOwner != null && prevOwner != target)
            {
                prevOwner.EquippedStratagemId = 0;
                prevOwner.EquippedStratagemName = "未装配";
            }
            target.EquippedStratagemId = stratagemId;
            target.EquippedStratagemName = stratagemName;
            return prevOwner != target ? prevOwner : null;
        }

        public List<GeneralRecord> FilterByTroop(GeneralTroopFilter filter)
        {
            var result = new List<GeneralRecord>(_all.Count);
            for (int i = 0; i < _all.Count; i++)
            {
                var g = _all[i];
                if (MatchesTroop(g, filter))
                {
                    result.Add(g);
                }
            }
            return result;
        }

        public int CountByTroop(GeneralTroopFilter filter)
        {
            if (filter == GeneralTroopFilter.All) return _all.Count;
            int count = 0;
            for (int i = 0; i < _all.Count; i++)
            {
                if (MatchesTroop(_all[i], filter)) count++;
            }
            return count;
        }

        public long ComputeTotalRosterPower()
        {
            long total = 0;
            for (int i = 0; i < _all.Count; i++)
            {
                total += _all[i].CombatPower;
            }
            return total;
        }

        public bool TryLevelUp(GeneralRecord general, int steps, out long copperSpent, out long powerDelta)
        {
            copperSpent = 0;
            powerDelta = 0;
            if (general == null || general.Level >= general.MaxLevel) return false;

            long beforePower = general.CombatPower;
            int actual = Math.Min(steps, general.MaxLevel - general.Level);
            for (int i = 0; i < actual; i++)
            {
                copperSpent += general.NextLevelCopperCost;
                general.Level++;
            }
            powerDelta = general.CombatPower - beforePower;
            return actual > 0;
        }

        public bool TryAwaken(GeneralRecord general, out long copperSpent, out long powerDelta)
        {
            copperSpent = 0;
            powerDelta = 0;
            if (general == null || general.Cultivation >= general.MaxCultivation) return false;

            long beforePower = general.CombatPower;
            copperSpent = general.NextCultivationCopperCost;
            general.Cultivation++;
            powerDelta = general.CombatPower - beforePower;
            return true;
        }

        public bool TryForgeWeapon(GeneralRecord general, out long copperSpent, out long powerDelta)
        {
            return TryUpgradeWeapon(general, 1, out copperSpent, out powerDelta);
        }

        public bool TryUpgradeWeapon(GeneralRecord general, int steps, out long copperSpent, out long powerDelta)
        {
            copperSpent = 0;
            powerDelta = 0;
            if (general == null || general.WeaponLevel >= GeneralRecord.InnateMaxLevel) return false;

            long beforePower = general.CombatPower;
            int actual = Math.Min(steps, GeneralRecord.InnateMaxLevel - general.WeaponLevel);
            for (int i = 0; i < actual; i++)
            {
                copperSpent += general.NextWeaponCopperCost;
                general.WeaponLevel++;
            }
            powerDelta = Math.Max(3200L * actual, general.CombatPower - beforePower);
            return actual > 0;
        }

        public bool TryTrainPotential(GeneralRecord general, out long copperSpent, out long powerDelta)
        {
            copperSpent = 0;
            powerDelta = 0;
            if (general == null || general.PotentialLevel >= 20) return false;
            general.PotentialLevel++;
            copperSpent = 12000L + general.PotentialLevel * 2500L;
            powerDelta = 18500L * general.QualityRank;
            return true;
        }

        public bool TryStarUp(GeneralRecord general, out long powerDelta)
        {
            powerDelta = 0;
            if (general == null || !general.CanStarUp) return false;
            general.OwnedShards -= general.ShardsForNextStar;
            general.StarLevel++;
            powerDelta = 68000L * general.QualityRank;
            return true;
        }

        public bool TryDivineBreak(GeneralRecord general, out long copperSpent, out long powerDelta)
        {
            copperSpent = 0;
            powerDelta = 0;
            if (general == null || general.DivineRank >= 18) return false;
            general.DivineRank++;
            copperSpent = 25000L + general.DivineRank * 8000L;
            powerDelta = 42000L * general.QualityRank;
            return true;
        }

        public bool TryUpgradeGear(GeneralRecord general, int slotIdx, int steps, bool refineMode, out long copperSpent, out long powerDelta)
        {
            copperSpent = 0;
            powerDelta = 0;
            if (general == null || slotIdx < 0 || slotIdx >= 4) return false;
            int[] arr = refineMode ? general.GearRefine : general.GearEnhance;
            if (arr[slotIdx] >= GeneralRecord.InnateMaxLevel) return false;
            int actual = Math.Min(steps, GeneralRecord.InnateMaxLevel - arr[slotIdx]);
            arr[slotIdx] += actual;
            general.EquipEnhance = general.GearEnhance[0];
            copperSpent = actual * (18500L + arr[slotIdx] * 120L);
            powerDelta = actual * 4800L * general.QualityRank;
            return actual > 0;
        }

        public bool TryUpgradeGem(GeneralRecord general, int steps, out long copperSpent, out long powerDelta)
        {
            copperSpent = 0;
            powerDelta = 0;
            if (general == null || general.GemAverageLevel >= GeneralRecord.InnateMaxLevel) return false;
            int actual = Math.Min(steps, GeneralRecord.InnateMaxLevel - general.GemAverageLevel);
            general.GemAverageLevel += actual;
            copperSpent = actual * (12000L + general.GemAverageLevel * 95L);
            powerDelta = actual * 3600L * general.QualityRank;
            return actual > 0;
        }

        public bool TryUpgradeSeal(GeneralRecord general, int steps, out long copperSpent, out long powerDelta)
        {
            copperSpent = 0;
            powerDelta = 0;
            if (general == null || general.SealRank >= GeneralRecord.InnateMaxLevel) return false;
            int actual = Math.Min(steps, GeneralRecord.InnateMaxLevel - general.SealRank);
            general.SealRank += actual;
            copperSpent = actual * (15000L + general.SealRank * 110L);
            powerDelta = actual * 4100L * general.QualityRank;
            return actual > 0;
        }

        public void FreeRebirth(GeneralRecord general, out string detachedStratagem)
        {
            detachedStratagem = general.EquippedStratagemId > 0 ? general.EquippedStratagemName : null;
            general.Level = 1;
            general.PotentialLevel = 0;
            general.DivineRank = 0;
            general.Cultivation = 0;
            general.PassiveLevel = 1;
            general.UltimateLevel = 1;
            general.WeaponLevel = 0;
            general.SealRank = 1;
            general.EquipEnhance = 0;
            for (int i = 0; i < 4; i++) { general.GearEnhance[i] = 0; general.GearRefine[i] = 0; }
            general.GemAverageLevel = 1;
            for (int i = 0; i < 3; i++) general.TalentBranchLv[i] = 0;
            general.EquippedStratagemId = 0;
            general.EquippedStratagemName = "未装配";
        }

        private static bool MatchesTroop(GeneralRecord g, GeneralTroopFilter filter)
        {
            return filter switch
            {
                GeneralTroopFilter.All => true,
                GeneralTroopFilter.Spear => string.Equals(g.Troop, "spear", StringComparison.OrdinalIgnoreCase),
                GeneralTroopFilter.Shield => string.Equals(g.Troop, "shield", StringComparison.OrdinalIgnoreCase),
                GeneralTroopFilter.Cavalry => string.Equals(g.Troop, "cav", StringComparison.OrdinalIgnoreCase),
                GeneralTroopFilter.Archer => string.Equals(g.Troop, "archer", StringComparison.OrdinalIgnoreCase),
                _ => true
            };
        }
    }
}
