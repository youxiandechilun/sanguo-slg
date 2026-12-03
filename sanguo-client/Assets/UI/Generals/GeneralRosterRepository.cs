using System;
using System.Collections.Generic;
using System.IO;
using Newtonsoft.Json.Linq;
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

        // 运行时养成状态（v3.6: 四件套/灵玉/神器/将印均为武将天生自带、直耗道具升级并演进外观；仅锦囊收集装卸）
        public int Level;
        public int Cultivation; // 觉醒阶 0..15
        public int WeaponLevel; // 自带神器/专武进阶 0..30（外观 5 阶演进）
        public int SealRank = 1; // 自带将印兵符 1..5 品（外观 5 阶演进）
        public string EquipQuality = "white"; // 自带四件套品质 white..mythic（外观 7 阶演进）
        public int EquipEnhance; // 自带四件套强化 0..300
        public int GemAverageLevel = 1; // 自带灵玉槽等级 1..30（外观 6 阶演进）
        public int EquippedStratagemId; // 唯一可收集与自由装卸的自由锦囊 ID（0 表示未装配）
        public int StarLevel;   // 本体碎片升星 1..5
        public int OwnedShards; // 当前持有本体碎片
        public bool Deployed;

        public string EquipmentAppearanceName => EquipQuality switch
        {
            "green" => "精钢军备",
            "blue" => "玄铁虎贲",
            "purple" => "紫金流云",
            "orange" => "炎阳龙鳞",
            "red" => "赤霄无双",
            "mythic" => "乾坤神话",
            _ => "凡铁素装"
        };

        public string WeaponAppearanceName => WeaponLevel >= 16 ? "九霄神威"
            : WeaponLevel >= 11 ? "赤霄圣器"
            : WeaponLevel >= 6 ? "流霜灵兵"
            : WeaponLevel >= 1 ? "百炼玄锋"
            : "初铸胚刃";

        public string GemAppearanceName => GemAverageLevel >= 26 ? "仙魄帝玉"
            : GemAverageLevel >= 21 ? "天曜圣玉"
            : GemAverageLevel >= 16 ? "玄纹神玉"
            : GemAverageLevel >= 11 ? "华彩宝玉"
            : GemAverageLevel >= 6 ? "琢光灵玉"
            : "璞玉原石";

        public string SealAppearanceName => SealRank switch
        {
            2 => "青铜虎符",
            3 => "鎏银将印",
            4 => "赤金帅印",
            >= 5 => "传国龙玺",
            _ => "玄铁兵符"
        };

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

        public void ParseFromJson(string json)
        {
            _all.Clear();
            var arr = JArray.Parse(json);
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
                if ((quality == "gold" || quality == "red") && deployedCount < 5)
                {
                    deploy = true;
                    deployedCount++;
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
            copperSpent = 0;
            powerDelta = 0;
            if (general == null || general.WeaponLevel >= 10) return false;

            long beforePower = general.CombatPower;
            copperSpent = general.NextWeaponCopperCost;
            general.WeaponLevel++;
            powerDelta = general.CombatPower - beforePower;
            return true;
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
