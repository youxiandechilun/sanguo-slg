using System.Collections;
using System.Linq;
using NUnit.Framework;
using Sanguo.Domains.Growth;
using Sanguo.UI;
using UnityEngine.TestTools;
using UnityEngine.UIElements;

namespace Sanguo.Tests.Integration
{
    public sealed partial class FormalLoginSmokeTests
    {
        private const string InnateGrowthAddress = "http://127.0.0.1:18127";

        [UnityTest]
        public IEnumerator VipAndLegacyWashReadTheOfficialRoleState()
        {
            const string address = "http://127.0.0.1:18129";
            VisualElement root = null;
            yield return SignInPreparedRole(SeasonFieldFixture, address, value => root = value);
            var app = LoginSessionState.App;
            Assert.That(app.Account.Store.Snapshot.Status.VipLevel, Is.EqualTo(18));
            yield return OpenPlayerHub(root, "vipButton", "商行与福利");
            yield return WaitUntil(() => app.Commercial.Store.Snapshot.Status?.Vip?.Level == 18 &&
                root.Q("playerHubBody").Query<Label>().ToList().Any(label => label.text == "VIP 18"),
                "正式 VIP18 权益未显示");
            var commercial = app.Commercial.Store.Snapshot.Status;
            Assert.That(commercial.NetPaidFen, Is.EqualTo(29999400));
            Assert.That(commercial.Vip.StaminaBuys, Is.EqualTo(20));
            Assert.That(commercial.Vip.QuickAfk, Is.EqualTo(18));
            Assert.That(root.Q("playerHubBody").Query<Label>().ToList().Any(label =>
                label.text?.Contains("体力购次 20 · 快速挂机 18") == true), Is.True);
            Click(root, "playerHubClose");

            Click(root, "btnGenerals");
            yield return EnterFormalRosterHero(root, 6401);
            Click(root, "detailTabGear");
            yield return WaitUntil(() => GrowthSlot(root, "头盔")?.enabledInHierarchy == true, "旧头盔详情未就绪");
            Click(GrowthSlot(root, "头盔"));
            const string legacy = "CritDmg · 品阶 2 · 档位 29";
            yield return WaitUntil(() => root.Q("detailPaneDynamic").Query<Label>().ToList()
                .Any(label => label.text?.Contains(legacy) == true), "旧词条的正式档位未按存档展示");
            var original = app.Growth.Store.Snapshot.Status.Growth.Hero.Equipment["helm"].Affixes;
            Assert.That(original.Any(affix => affix.Stat == "CritDmg" && affix.Tier == 2 && affix.Roll == 29), Is.True);
        }

        [UnityTest]
        public IEnumerator InnateRefinementJadeAndSealUseOfficialProgressionAndRestore()
        {
            yield return VerifyFormalRefinement();
            yield return VerifyFormalJade();
            yield return VerifyFormalSeal();
        }

        private static IEnumerator VerifyFormalRefinement()
        {
            const string fixture = "SANGUO_REFINEMENT_DELIVERY_FIXTURE";
            VisualElement root = null;
            yield return SignInPreparedRole(fixture, InnateGrowthAddress, value => root = value);
            var app = LoginSessionState.App;
            Click(root, "btnGenerals");
            yield return EnterFormalRosterHero(root, 3401);
            var weapon = app.Growth.Store.Snapshot.Status.Growth.Hero.Equipment["weapon"];
            Assert.That((weapon.Quality, weapon.Refine), Is.EqualTo(("green", 5)));
            Click(root, "detailTabGear");
            yield return WaitUntil(() => FindGrowthButton(root, "升品")?.enabledInHierarchy == true, "绿品精炼 5 后未开放升品");
            Click(FindGrowthButton(root, "升品"));
            yield return WaitUntil(() => app.Growth.Store.Snapshot.LastReceipt?.Hero?.Equipment["weapon"].Quality == "blue" &&
                app.Inventory.Store.Snapshot.QuantityOf("equip_stone") == 890 && app.Inventory.Store.Snapshot.QuantityOf("refine_iron") == 280,
                "升品未按正式配表扣除 80 强化石、25 精炼铁");
            yield return SignInPreparedRole(fixture, InnateGrowthAddress, value => root = value);
            app = LoginSessionState.App;
            Click(root, "btnGenerals");
            yield return EnterFormalRosterHero(root, 3401);
            Assert.That(app.Growth.Store.Snapshot.Status.Growth.Hero.Equipment["weapon"].Quality, Is.EqualTo("blue"));
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf("refine_iron"), Is.EqualTo(280));
        }

        private static IEnumerator VerifyFormalJade()
        {
            const string fixture = "SANGUO_JADE_DELIVERY_FIXTURE";
            VisualElement root = null;
            yield return SignInPreparedRole(fixture, InnateGrowthAddress, value => root = value);
            var app = LoginSessionState.App;
            Click(root, "btnGenerals");
            yield return EnterFormalRosterHero(root, 3401);
            Click(root, "detailTabJade");
            yield return WaitUntil(() => FindGrowthButton(root, "升级灵玉")?.enabledInHierarchy == true, "正式默认红灵玉不可升级");
            Click(FindGrowthButton(root, "升级灵玉"));
            yield return WaitUntil(() => app.Growth.Store.Snapshot.LastReceipt?.Hero?.GemSlots.Any(slot => slot.Slot == 1 && slot.ItemId == "gem_ruby_2") == true &&
                app.Inventory.Store.Snapshot.QuantityOf("gem_polish_dust") == 98 &&
                app.Inventory.Store.Snapshot.QuantityOf("copper") == 63940, "升级未按正式配表扣除 2 研磨砂和 1060 铜钱");
            yield return WaitUntil(() => FindGrowthButton(root, "切换为琥珀")?.enabledInHierarchy == true, "升级后的槽位未开放免费切换");
            Click(FindGrowthButton(root, "切换为琥珀"));
            yield return WaitUntil(() => app.Growth.Store.Snapshot.LastReceipt?.Hero?.GemSlots.Any(slot => slot.Slot == 1 && slot.ItemId == "gem_amber_2") == true,
                "正式切换未保留槽位等级");
            yield return SignInPreparedRole(fixture, InnateGrowthAddress, value => root = value);
            app = LoginSessionState.App;
            Click(root, "btnGenerals");
            yield return EnterFormalRosterHero(root, 3401);
            Assert.That(app.Growth.Store.Snapshot.Status.Growth.Hero.GemSlots.Single(slot => slot.Slot == 1).ItemId, Is.EqualTo("gem_amber_2"));
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf("copper"), Is.EqualTo(63940));
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf("gem_polish_dust"), Is.EqualTo(98));
        }

        private static IEnumerator VerifyFormalSeal()
        {
            const string fixture = "SANGUO_SEAL_DELIVERY_FIXTURE";
            VisualElement root = null;
            yield return SignInPreparedRole(fixture, InnateGrowthAddress, value => root = value);
            var app = LoginSessionState.App;
            Click(root, "btnGenerals");
            yield return EnterFormalRosterHero(root, 3401);
            var hero = app.Growth.Store.Snapshot.Status.Growth.Hero;
            Assert.That((hero.SealId, hero.SealRank), Is.EqualTo(("tiger", 10)));
            Click(root, "detailTabSeal");
            yield return WaitUntil(() => FindGrowthButton(root, "升级将印")?.enabledInHierarchy == true, "伏虎符未开放正式升阶");
            Click(FindGrowthButton(root, "升级将印"));
            yield return WaitUntil(() => app.Growth.Store.Snapshot.LastReceipt?.Hero?.SealRank == 11 &&
                app.Inventory.Store.Snapshot.QuantityOf("seal_shard") == 105 && app.Inventory.Store.Snapshot.QuantityOf("jade_powder") == 125,
                "将印升阶未实际扣除 70 将印碎片和 40 铸魂粉");
            yield return WaitUntil(() => FindGrowthButton(root, "切换为青玉印")?.enabledInHierarchy == true, "已强化的将印不允许免费切换形态");
            Click(FindGrowthButton(root, "切换为青玉印"));
            yield return WaitUntil(() => app.Growth.Store.Snapshot.LastReceipt?.Hero?.SealId == "jade", "正式回执未切换为青玉印");
            yield return SignInPreparedRole(fixture, InnateGrowthAddress, value => root = value);
            app = LoginSessionState.App;
            Click(root, "btnGenerals");
            yield return EnterFormalRosterHero(root, 3401);
            hero = app.Growth.Store.Snapshot.Status.Growth.Hero;
            Assert.That((hero.SealId, hero.SealRank, InnateAppearanceResolver.ResolveSeal(hero.SealRank).Tier), Is.EqualTo(("jade", 11, 2)));
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf("seal_shard"), Is.EqualTo(105));
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf("jade_powder"), Is.EqualTo(125));
        }
    }
}
