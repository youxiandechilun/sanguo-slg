using System;
using System.Globalization;
using System.Numerics;
using System.Threading.Tasks;
using Newtonsoft.Json;
using Newtonsoft.Json.Linq;
using NUnit.Framework;
using Sanguo.Domains.Growth;

namespace Sanguo.Tests.Batch2
{
    public sealed class GrowthTests
    {
        private const string AccountData = "{\"level\":25,\"server_day\":4}";
        private const long ItemId = 701234567890123457;
        private const string VersionData = "{\"version\":0,\"growth\":{\"account\":" + AccountData + "}}";

        [Test]
        public async Task GrowthStatusNormalizesCollectionsAndReadsStringAmountMaps()
        {
            var transport = new ScriptedTransport();
            var service = new GrowthService(transport.CreateClient());
            transport.Expect("growth.status", "{\"general_id\":3401,\"instance_id\":\"legacy:g1:artifact\"}",
                "{\"version\":42,\"growth\":{\"account\":{\"level\":25,\"technology\":{\"economy_1\":\"9007199254740993\"},\"titles\":null}," +
                "\"hero\":{\"unit_id\":\"g701234567890123456\",\"general_id\":3401,\"level\":24,\"talents\":{\"branch\":null}}," +
                "\"pending_affixes\":{\"helm\":[{\"stat\":\"HP\",\"tier\":1,\"roll\":3}]}," +
                "\"academy_projects\":{\"economy_1\":{\"target\":\"1\",\"quoted\":{\"copper\":\"9007199254740992\"},\"paid\":null}},\"items\":null}}");

            var result = await service.RefreshAsync(3401, "legacy:g1:artifact");
            Assert.That(result.Version, Is.EqualTo(42L));
            Assert.That(result.Growth.Hero.UnitId, Is.EqualTo("g701234567890123456"));
            Assert.That(result.Growth.Hero.Talents["branch"], Is.Empty);
            Assert.That(result.Growth.Account.Technology["economy_1"], Is.EqualTo(new BigInteger(9007199254740993L)));
            Assert.That(result.Growth.Account.Titles, Is.Empty);
            Assert.That(result.Growth.PendingAffixes["helm"][0].Roll, Is.EqualTo(3));
            Assert.That(result.Growth.AcademyProjects["economy_1"].Quoted["copper"], Is.EqualTo(new BigInteger(9007199254740992L)));
            Assert.That(result.Growth.AcademyProjects["economy_1"].Paid, Is.Empty);
            Assert.That(result.Growth.Items, Is.Empty);
            Assert.That(new HeroGrowthLimit(25).CanReach(26), Is.False);
            Assert.That(new HeroGrowthLimit(210).LevelCap, Is.EqualTo(200));
            Assert.That(new HeroGrowthLimit(25).CanUpgradeQuality, Is.False);
            transport.VerifyComplete();
        }

        [Test]
        public async Task AcademyStatusRoundTripsExactDecimalStringsBeyondInt64()
        {
            const string level = "9999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999";
            const string target = "10000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000";
            const string quoted = "18446744073709551617";
            const string paid = "9223372036854775808";
            var transport = new ScriptedTransport();
            var service = new GrowthService(transport.CreateClient());
            transport.Expect("growth.status", "{}",
                "{\"version\":42,\"growth\":{\"account\":{\"level\":25,\"technology\":{\"economy_1\":\"" + level + "\",\"economy_2\":\"0\"}}," +
                "\"academy_projects\":{\"economy_1\":{\"target\":\"" + target + "\",\"quoted\":{\"copper\":\"" + quoted +
                "\"},\"paid\":{\"copper\":\"" + paid + "\"}}}}}");

            var status = await service.RefreshAsync();
            var technology = status.Growth.Account.Technology;
            var project = status.Growth.AcademyProjects["economy_1"];
            Assert.That(technology["economy_1"] + BigInteger.One, Is.EqualTo(BigInteger.Parse(target, CultureInfo.InvariantCulture)));
            Assert.That(technology["economy_2"], Is.EqualTo(BigInteger.Zero));
            Assert.That(project.Target, Is.EqualTo(target));
            Assert.That(project.Quoted["copper"] - project.Paid["copper"],
                Is.EqualTo(new BigInteger(long.MaxValue) + 2));

            var json = JObject.Parse(JsonConvert.SerializeObject(status));
            var serializedTechnology = json["growth"]["account"]["technology"];
            var serializedProject = json["growth"]["academy_projects"]["economy_1"];
            Assert.That(serializedTechnology["economy_1"].Type, Is.EqualTo(JTokenType.String));
            Assert.That((string)serializedTechnology["economy_1"], Is.EqualTo(level));
            Assert.That((string)serializedTechnology["economy_2"], Is.EqualTo("0"));
            Assert.That((string)serializedProject["target"], Is.EqualTo(target));
            Assert.That(serializedProject["quoted"]["copper"].Type, Is.EqualTo(JTokenType.String));
            Assert.That((string)serializedProject["quoted"]["copper"], Is.EqualTo(quoted));
            Assert.That(serializedProject["paid"]["copper"].Type, Is.EqualTo(JTokenType.String));
            Assert.That((string)serializedProject["paid"]["copper"], Is.EqualTo(paid));
            transport.VerifyComplete();
        }

        [TestCase("\"\"")]
        [TestCase("\"-1\"")]
        [TestCase("\"+1\"")]
        [TestCase("\"01\"")]
        [TestCase("\" 1\"")]
        [TestCase("\"1.5\"")]
        [TestCase("\"1e3\"")]
        [TestCase("1")]
        [TestCase("null")]
        public void AcademyStatusRejectsInvalidDecimalTokens(string token)
        {
            var json = "{\"technology\":{\"economy_1\":" + token + "}}";
            Assert.Throws<JsonSerializationException>(() => JsonConvert.DeserializeObject<AccountGrowth>(json));
        }

        [Test]
        public async Task ItemsAndRebirthUseDistinctInstanceAndCursorTypes()
        {
            var transport = new ScriptedTransport();
            var service = new GrowthService(transport.CreateClient());
            transport.Expect("growth.items", "{}", "{\"items\":[{\"id\":\"701234567890123457\",\"kind\":\"gem\",\"item_id\":\"gem_ruby_12\"}],\"next_after_id\":\"701234567890123457\"}");
            transport.Expect("growth.items", "{\"after_id\":\"701234567890123457\"}", "{\"items\":null}");
            transport.Expect("growth.rebirthPreview", "{\"general_id\":3401}",
                "{\"version\":8,\"general_id\":3401,\"refunds\":[{\"item_id\":\"gold\",\"quantity\":50}],\"detached_instances\":null}");

            var first = await service.RefreshItemsAsync();
            var next = await service.LoadMoreItemsAsync();
            var preview = await service.PreviewRebirthAsync(3401);
            Assert.That(first.NextAfterId, Is.EqualTo(ItemId));
            Assert.That(next.Items[0].Id, Is.EqualTo("701234567890123457"));
            Assert.That(next.NextAfterId, Is.Zero);
            Assert.That(preview.DetachedInstances, Is.Empty);
            Assert.That(preview.Refunds[0].Quantity, Is.EqualTo(50L));
            transport.VerifyComplete();
        }

        [Test]
        public async Task PhysicalMaterialOptionsAreFrozenAndAbsentOptionsAreOmitted()
        {
            var transport = new ScriptedTransport();
            var service = new GrowthService(transport.CreateClient());
            var materials = new[] { new GrowthIngredient("wash_stone", 3, useReserved: true) };
            var slots = new[] { 2 };
            var op = new GrowthOperation(GrowthAction.Wash, 61, 9, 3401, slot: "helm",
                ingredients: materials, keepSlots: slots, count: 3);
            materials[0] = new GrowthIngredient("unrelated", 9);
            slots[0] = 3;

            transport.Expect("growth.apply",
                "{\"request_id\":\"wash\",\"action\":\"wash\",\"expected_version\":61,\"module_id\":9,\"general_id\":3401,\"slot\":\"helm\",\"count\":3," +
                "\"ingredients\":[{\"asset\":\"wash_stone\",\"quantity\":3,\"use_reserved\":true}],\"keep_slots\":[2]}",
                "{\"request_id\":\"wash\",\"version\":62,\"new_instances\":null,\"changes\":[{\"item_id\":\"wash_stone\",\"quantity\":-3}]}");
            transport.Expect("growth.status", "{\"general_id\":3401}", "{\"version\":62,\"growth\":{\"account\":" + AccountData + "}}");
            var receipt = await service.ApplyAsync(op, "wash");

            Assert.That(receipt.Changes[0].Quantity, Is.EqualTo(-3L));
            Assert.That(receipt.NewInstances, Is.Empty);
            Assert.That(service.Store.Snapshot.Version, Is.EqualTo(62L));
            Assert.That(service.Store.Snapshot.RequiresStatusRefresh, Is.False);
            Assert.That(service.Store.Snapshot.RequiresItemRefresh, Is.True);
            transport.VerifyComplete();
        }

        [TestCase(GrowthAction.Rebirth, 0, "rebirth")]
        [TestCase(GrowthAction.Inherit, 0, "inherit")]
        [TestCase(GrowthAction.Upgrade, 1, "upgrade")]
        [TestCase(GrowthAction.Exchange, 3, "exchange")]
        [TestCase(GrowthAction.Synthesize, 6, "synthesize")]
        [TestCase(GrowthAction.Equip, 6, "equip")]
        [TestCase(GrowthAction.Materialize, 6, "materialize")]
        [TestCase(GrowthAction.Unequip, 6, "unequip")]
        [TestCase(GrowthAction.Upgrade, 7, "upgrade")]
        [TestCase(GrowthAction.Promote, 8, "promote")]
        [TestCase(GrowthAction.Wash, 9, "wash")]
        [TestCase(GrowthAction.Accept, 9, "accept")]
        [TestCase(GrowthAction.Discard, 9, "discard")]
        [TestCase(GrowthAction.Upgrade, 10, "upgrade")]
        [TestCase(GrowthAction.Switch, 10, "switch")]
        [TestCase(GrowthAction.Upgrade, 11, "upgrade")]
        [TestCase(GrowthAction.Upgrade, 12, "upgrade")]
        [TestCase(GrowthAction.Switch, 12, "switch")]
        [TestCase(GrowthAction.Feed, 17, "feed")]
        [TestCase(GrowthAction.Acquire, 17, "acquire")]
        [TestCase(GrowthAction.Tack, 17, "tack")]
        [TestCase(GrowthAction.Consult, 19, "consult")]
        [TestCase(GrowthAction.Unlock, 19, "unlock")]
        [TestCase(GrowthAction.Appoint, 19, "appoint")]
        [TestCase(GrowthAction.Visit, 20, "visit")]
        [TestCase(GrowthAction.VisitBonus, 20, "visit_bonus")]
        [TestCase(GrowthAction.CommissionStart, 20, "commission_start")]
        [TestCase(GrowthAction.CommissionClaim, 20, "commission_claim")]
        [TestCase(GrowthAction.Inspect, 21, "inspect")]
        [TestCase(GrowthAction.Deposit, 24, "deposit")]
        [TestCase(GrowthAction.Preview, 30, "preview")]
        [TestCase(GrowthAction.Refine, 30, "refine")]
        public async Task GrowthActionNamesAreSerializedAsDocumented(GrowthAction action, int moduleId, string actionName)
        {
            var generalId = moduleId == 0 ? 3401 : 0;
            var target = action == GrowthAction.Inherit ? 3402 : 0;
            var transport = new ScriptedTransport();
            var service = new GrowthService(transport.CreateClient());
            var fields = moduleId == 0 ? ",\"general_id\":3401" : ",\"module_id\":" + moduleId;
            if (target > 0) fields += ",\"target_general_id\":3402";
            transport.Expect("growth.apply",
                "{\"request_id\":\"act\",\"action\":\"" + actionName + "\",\"expected_version\":0" + fields + "}",
                "{\"request_id\":\"act\",\"version\":0,\"account\":" + AccountData + "}");
            if (action is not (GrowthAction.Inspect or GrowthAction.Preview))
                transport.Expect("growth.status", generalId == 0 ? "{}" : "{\"general_id\":3401}", VersionData);

            var receipt = await service.ApplyAsync(new GrowthOperation(action, 0, moduleId, generalId, target), "act");

            Assert.That(receipt.Account.Level, Is.EqualTo(25));
            transport.VerifyComplete();
        }

        [Test]
        public void InnateGearGemsWeaponSealRejectCollectibleEquipAndEvolveAppearance()
        {
            // 仅自由锦囊（模块 6）支持收集与装卸；四件套(7)、灵玉(10)、神器(11)、将印(12)均为武将自带直升
            Assert.That(GrowthOperation.Supports(6, GrowthAction.Equip), Is.True);
            Assert.That(GrowthOperation.Supports(6, GrowthAction.Unequip), Is.True);
            Assert.That(GrowthOperation.Supports(7, GrowthAction.Equip), Is.False);
            Assert.That(GrowthOperation.Supports(7, GrowthAction.Forge), Is.False);
            Assert.That(GrowthOperation.Supports(10, GrowthAction.Equip), Is.False);
            Assert.That(GrowthOperation.Supports(10, GrowthAction.Synthesize), Is.False);
            Assert.That(GrowthOperation.Supports(11, GrowthAction.Equip), Is.False);
            Assert.That(GrowthOperation.Supports(12, GrowthAction.Equip), Is.False);

            // 升级/进阶驱动 36 阶 × 10 级（共 360 级）外观阶位演进
            Assert.That(InnateAppearanceResolver.MaxStage, Is.EqualTo(36));
            Assert.That(InnateAppearanceResolver.LevelsPerStage, Is.EqualTo(10));
            Assert.That(InnateAppearanceResolver.MaxLevel, Is.EqualTo(360));
            Assert.That(InnateAppearanceResolver.ToStageAndSubLevel(1), Is.EqualTo((1, 1)));
            Assert.That(InnateAppearanceResolver.ToStageAndSubLevel(10), Is.EqualTo((1, 10)));
            Assert.That(InnateAppearanceResolver.ToStageAndSubLevel(11), Is.EqualTo((2, 1)));
            Assert.That(InnateAppearanceResolver.ToStageAndSubLevel(360), Is.EqualTo((36, 10)));

            Assert.That(InnateAppearanceResolver.ResolveEquipment(0).Tier, Is.EqualTo(1));
            Assert.That(InnateAppearanceResolver.ResolveEquipment(360).Tier, Is.EqualTo(36));
            Assert.That(InnateAppearanceResolver.ResolveGem(1).Tier, Is.EqualTo(1));
            Assert.That(InnateAppearanceResolver.ResolveGem(360).Tier, Is.EqualTo(36));
            Assert.That(InnateAppearanceResolver.ResolveWeapon(0).Tier, Is.EqualTo(1));
            Assert.That(InnateAppearanceResolver.ResolveWeapon(360).Tier, Is.EqualTo(36));
            Assert.That(InnateAppearanceResolver.ResolveSeal(1).Tier, Is.EqualTo(1));
            Assert.That(InnateAppearanceResolver.ResolveSeal(360).Tier, Is.EqualTo(36));
        }
    }
}
