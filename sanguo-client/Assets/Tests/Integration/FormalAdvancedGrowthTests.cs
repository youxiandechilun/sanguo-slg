using System.Collections;
using System.Globalization;
using System.Linq;
using NUnit.Framework;
using Sanguo.UI;
using UnityEngine;
using UnityEngine.TestTools;
using UnityEngine.UIElements;

namespace Sanguo.Tests.Integration
{
    public sealed partial class FormalLoginSmokeTests
    {
        [UnityTest]
        public IEnumerator LordCodexAndChroniclesUseReadOnlyFormalCollection()
        {
            const string address = "http://127.0.0.1:18126";
            VisualElement root = null;
            yield return SignInPreparedRole(SeasonFieldFixture, address, value => root = value);
            var app = LoginSessionState.App;
            var wallet = app.Inventory.Store.Snapshot.Quantities;
            TapSeasonBuilding("academy");
            yield return WaitUntil(() => IsUsable(root, "lordGrowthModule_21") && app.Growth.Store.Snapshot.Status != null,
                "主城太学院没有读到点将录模块");
            long version = app.Growth.Store.Snapshot.Version;
            Click(root, "lordGrowthModule_21");
            yield return WaitUntil(() => root.Q<Label>("lordCodexSummary")?.text.Contains("收录 11/280 · 积分 112") == true,
                "点将录未展示正式收录、积分和等级");
            Assert.That(root.Q<Label>("lordCodexPassive").text, Is.EqualTo("全军攻击、防御、生命各 +1.5%"));
            var roster = root.Q<ListView>("lordCodexEntries");
            Assert.That(roster.itemsSource.Count, Is.EqualTo(280));

            Click(root, "lordCodexFilterCollected");
            yield return WaitUntil(() => roster.itemsSource.Count == 11, "已收录列表未遵守正式归属");
            var collected = app.Growth.Store.Snapshot.LastReceipt.Account.OwnedStars.Keys
                .Select(key => int.Parse(key, CultureInfo.InvariantCulture)).OrderBy(id => id).ToList();
            roster.ScrollToItem(collected.IndexOf(3401));
            yield return WaitUntil(() => root.Q<VisualElement>("lordCodexEntry_3401") != null, "无法定位历史觉醒武将");
            var historical = root.Q<VisualElement>("lordCodexEntry_3401");
            Assert.That(historical.Q<Label>("lordCodexEntryPeakAwakening").text, Is.EqualTo("1"));

            Click(root, "lordCodexFilterAll");
            yield return WaitUntil(() => roster.itemsSource.Count == 280, "切换全部未恢复完整目录");
            var ids = app.Config.Generals.Keys.OrderBy(id => id).ToList();
            roster.ScrollToItem(ids.IndexOf(4401));
            yield return WaitUntil(() => root.Q<VisualElement>("lordCodexEntry_4401")?.Q<Label>("lordCodexEntryStatus")?.text == "未收录",
                "无归属的吕布被错误显示为已收录");

            Click(root, "lordGrowthModule_22");
            yield return WaitUntil(() => root.Q<VisualElement>("lordGrowthOptions")?.Query<Label>().ToList()
                .Any(label => label.text == "无双飞将列传" && label.parent.Query<Label>().ToList()
                    .Any(progress => progress.text == "4/4 组·已共鸣")) == true, "未按正式持有状态显示无双飞将共鸣");
            Assert.That(app.Growth.Store.Snapshot.Version, Is.EqualTo(version));
            Assert.That(app.Inventory.Store.Snapshot.Quantities, Is.EqualTo(wallet));
        }

        [UnityTest]
        public IEnumerator HeroBondsShowTheOfficialActiveCardAndIndependentEffects()
        {
            const string address = "http://127.0.0.1:18128";
            VisualElement root = null;
            yield return SignInPreparedRole(SeasonFieldFixture, address, value => root = value);
            Click(root, "btnGenerals");
            yield return EnterFormalRosterHero(root, 3201);
            Click(root, "detailTabBond");
            yield return WaitUntil(() => BondEffectShown(root, "长坂护主", "2 星", "0.16") &&
                BondEffectShown(root, "月下白马", "1 星", "0.4"), "正式主线预设没有显示两条独立的双将效果");
            Click(root, "worldEmblemBtn");

            yield return EnterFormalRosterHero(root, 3203);
            Click(root, "detailTabBond");
            yield return WaitUntil(() => BondEffectShown(root, "长坂护主", "同角色的另一位武将优先"),
                "同源备选卡未按正式主线编队让位给已上阵卡");
        }

        private static bool BondEffectShown(VisualElement root, string relation, params string[] parts)
        {
            var detail = root.Q<VisualElement>("detailPaneDynamic");
            return detail?.Query<Label>().ToList().Any(label => label.text == relation && label.parent.Query<Label>()
                .ToList().Any(effect => parts.All(part => effect.text?.Contains(part) == true))) == true;
        }

        [UnityTest]
        public IEnumerator ArtifactAndStarUpgradesUseEachFormalHeroAndRestoreTheirRanks()
        {
            const string address = "http://127.0.0.1:18124";
            var cases = new[] { (id: 1101, rank: 10, cost: 50), (id: 5404, rank: 14, cost: 66), (id: 6401, rank: 29, cost: 126) };
            VisualElement root = null;
            yield return SignInPreparedRole(SeasonFieldFixture, address, value => root = value);
            var app = LoginSessionState.App;
            long stones = app.Inventory.Store.Snapshot.QuantityOf("forge_stone");
            Click(root, "btnGenerals");
            foreach (var sample in cases)
            {
                yield return EnterFormalRosterHero(root, sample.id);
                var hero = app.Growth.Store.Snapshot.Status.Growth.Hero;
                Assert.That((hero.WeaponRank, hero.Stars), Is.EqualTo((sample.rank, 1)));
                Assert.That(app.Growth.Store.Snapshot.Status.Growth.Account.ServerDay, Is.EqualTo(11));
                string fragments = $"general_shard_{sample.id}";
                Assert.That(app.Inventory.Store.Snapshot.QuantityOf(fragments), Is.EqualTo(40));
                Click(root, "btnGeneralStarUp");
                yield return WaitUntil(() => app.Growth.Store.Snapshot.LastReceipt?.Hero?.GeneralId == sample.id &&
                    app.Growth.Store.Snapshot.LastReceipt.Hero.Stars == 2 &&
                    app.Inventory.Store.Snapshot.QuantityOf(fragments) == 0, $"武将 {sample.id} 未实际扣同卡碎片升星");

                Click(root, "detailTabWeapon");
                yield return WaitUntil(() => IsUsable(root, "btnGeneralForgeWeapon"), $"武将 {sample.id} 未开放第 11 日神器强化");
                string appearance = root.Q<Label>("weaponCurStageText").text;
                stones -= sample.cost;
                Click(root, "btnGeneralForgeWeapon");
                yield return WaitUntil(() => app.Growth.Store.Snapshot.LastReceipt?.Hero?.WeaponRank == sample.rank + 1 &&
                    app.Inventory.Store.Snapshot.QuantityOf("forge_stone") == stones, $"武将 {sample.id} 的正式神器强化未保存");
                if (sample.rank == 10)
                    Assert.That(root.Q<Label>("weaponCurStageText").text, Is.Not.EqualTo(appearance));
                Click(root, "worldEmblemBtn");
            }

            yield return SignInPreparedRole(SeasonFieldFixture, address, value => root = value);
            app = LoginSessionState.App;
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf("forge_stone"), Is.EqualTo(stones));
            Click(root, "btnGenerals");
            foreach (var sample in cases)
            {
                yield return EnterFormalRosterHero(root, sample.id);
                var hero = app.Growth.Store.Snapshot.Status.Growth.Hero;
                Assert.That((hero.WeaponRank, hero.Stars), Is.EqualTo((sample.rank + 1, 2)));
                Assert.That(app.Inventory.Store.Snapshot.QuantityOf($"general_shard_{sample.id}"), Is.Zero);
                Click(root, "worldEmblemBtn");
            }
        }

        private static IEnumerator EnterFormalRosterHero(VisualElement root, int generalId)
        {
            var app = LoginSessionState.App;
            string name = app.Config.Generals[generalId].Name.Replace('·', '-');
            Button card = null;
            yield return WaitUntil(() =>
            {
                card = root.Query<Button>(className: "gen-card").ToList()
                    .FirstOrDefault(button => button.Q<Label>(className: "gen-card-name")?.text.StartsWith(name) == true);
                return card != null;
            }, $"名册找不到正式武将 {generalId}");
            Click(card);
            yield return WaitUntil(() => app.Growth.Store.Snapshot.Status?.Growth.Hero?.GeneralId == generalId &&
                IsUsable(root, "btnGeneralStarUp"), $"武将 {generalId} 的详情未完成正式同步");
        }

        [UnityTest]
        public IEnumerator AwakeningStoneExchangeUsesFormalQuoteAndPersistsOneTrade()
        {
            const string address = "http://127.0.0.1:18122";
            const int generalId = 6401;
            VisualElement root = null;
            yield return SignInPreparedRole(SeasonFieldFixture, address, value => root = value);
            var app = LoginSessionState.App;
            string name = app.Config.Generals[generalId].Name.Replace('·', '-');
            Button HeroCard() => root.Query<Button>(className: "gen-card").ToList()
                .FirstOrDefault(button => button.Q<Label>(className: "gen-card-name")?.text.StartsWith(name) == true);

            Click(root, "btnGenerals");
            yield return WaitUntil(() => HeroCard() != null, "兑换角色缺少正式武将");
            Click(HeroCard());
            Click(root, "detailTabAwaken");
            const string exchange = "btnAwakenStoneExchange";
            const string confirm = "btnConfirmAwakenStoneExchange";
            const string cancel = "btnCancelAwakenStoneExchange";
            yield return WaitUntil(() => IsUsable(root, exchange), "无双石兑换未读取正式余额和快照");
            Assert.That(root.Q<Label>("awakenStoneExchangeQuote").text, Does.Contain("10 突破丹").And.Contain("1 无双石"));
            long pills = app.Inventory.Store.Snapshot.QuantityOf("break_pill");
            long stones = app.Inventory.Store.Snapshot.QuantityOf("wushuang_stone");
            int awakening = app.Growth.Store.Snapshot.Status.Growth.Hero.Awakening;

            Click(root, exchange);
            Assert.That(IsUsable(root, confirm), Is.True);
            Click(root, cancel);
            Assert.That(IsUsable(root, confirm), Is.False);
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf("break_pill"), Is.EqualTo(pills));
            Click(root, exchange);
            Click(root, confirm);
            yield return WaitUntil(() => app.Inventory.Store.Snapshot.QuantityOf("break_pill") == pills - 10 &&
                app.Inventory.Store.Snapshot.QuantityOf("wushuang_stone") == stones + 1 && IsUsable(root, exchange),
                "正式兑换未按显示价格一次入账");
            Assert.That(app.Growth.Store.Snapshot.LastReceipt.Hero.Awakening, Is.EqualTo(awakening));
            Assert.That(app.Growth.Store.Snapshot.LastReceipt.Changes.Single(change => change.ItemId == "break_pill").Quantity, Is.EqualTo(-10));
            Assert.That(app.Growth.Store.Snapshot.LastReceipt.Changes.Single(change => change.ItemId == "wushuang_stone").Quantity, Is.EqualTo(1));

            yield return SignInPreparedRole(SeasonFieldFixture, address, value => root = value);
            app = LoginSessionState.App;
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf("break_pill"), Is.EqualTo(pills - 10));
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf("wushuang_stone"), Is.EqualTo(stones + 1));
        }

        [UnityTest]
        public IEnumerator DivineAwakeningAndSeparateSkillsPersistThroughFormalHeroDetail()
        {
            const string address = "http://127.0.0.1:18122";
            const int generalId = 6401;
            VisualElement root = null;
            yield return SignInPreparedRole(SeasonFieldFixture, address, value => root = value);
            var app = LoginSessionState.App;
            string name = app.Config.Generals[generalId].Name.Replace('·', '-');
            Button HeroCard() => root.Query<Button>(className: "gen-card").ToList()
                .FirstOrDefault(button => button.Q<Label>(className: "gen-card-name")?.text.StartsWith(name) == true);

            Click(root, "btnGenerals");
            yield return WaitUntil(() => HeroCard() != null, "正式角色缺少用于突破的武将");
            Click(HeroCard());
            yield return WaitUntil(() => app.Growth.Store.Snapshot.Status?.Growth.Hero?.GeneralId == generalId,
                "详情未加载正式武将快照");
            var hero = app.Growth.Store.Snapshot.Status.Growth.Hero;
            Assert.That((hero.Divine, hero.Awakening, hero.PassiveLevel, hero.UltimateLevel), Is.EqualTo((0, 0, 1, 1)));
            var wallet = app.Inventory.Store.Snapshot;
            long pills = wallet.QuantityOf("break_pill");
            long stones = wallet.QuantityOf("wushuang_stone");
            long books = wallet.QuantityOf("skill_book");
            Assert.That(stones, Is.EqualTo(1), "夹具需经正式兑换预先备一枚无双石");

            Click(root, "detailTabAwaken");
            yield return WaitUntil(() => IsUsable(root, "btnGeneralDivine"), "神将材料或正式等级未就绪");
            Click(root, "btnGeneralDivine");
            yield return WaitUntil(() => app.Growth.Store.Snapshot.LastReceipt?.Hero?.Divine == 1 &&
                app.Inventory.Store.Snapshot.QuantityOf("break_pill") == pills - 50, "神将一阶未按正式价格入账");
            yield return null;
            Click(root, "btnGeneralAwaken");
            yield return WaitUntil(() => app.Growth.Store.Snapshot.LastReceipt?.Hero?.Awakening == 1 &&
                app.Inventory.Store.Snapshot.QuantityOf("break_pill") == pills - 55 &&
                app.Inventory.Store.Snapshot.QuantityOf("wushuang_stone") == 0, "觉醒一阶扣款未保存");

            Click(root, "detailTabStats");
            yield return WaitUntil(() => IsUsable(root, "btnUpgradePassiveSkill"), "正式被动技能升级不可用");
            Click(root, "btnUpgradePassiveSkill");
            yield return WaitUntil(() => app.Growth.Store.Snapshot.LastReceipt?.Hero?.PassiveLevel == 2 &&
                app.Inventory.Store.Snapshot.QuantityOf("skill_book") == books - 15, "被动未按正式回执升至二级");
            Assert.That(app.Growth.Store.Snapshot.LastReceipt.Hero.UltimateLevel, Is.EqualTo(1));
            yield return null;
            Click(root, "btnUpgradeUltSkill");
            yield return WaitUntil(() => app.Growth.Store.Snapshot.LastReceipt?.Hero?.UltimateLevel == 2 &&
                app.Inventory.Store.Snapshot.QuantityOf("skill_book") == books - 30, "大招未按正式回执升至二级");

            yield return SignInPreparedRole(SeasonFieldFixture, address, value => root = value);
            app = LoginSessionState.App;
            Click(root, "btnGenerals");
            yield return WaitUntil(() => HeroCard() != null, "重登后名册未恢复同一武将");
            Click(HeroCard());
            yield return WaitUntil(() => app.Growth.Store.Snapshot.Status?.Growth.Hero?.GeneralId == generalId,
                "重登后没有重新读取正式武将状态");
            hero = app.Growth.Store.Snapshot.Status.Growth.Hero;
            Assert.That((hero.Divine, hero.Awakening, hero.PassiveLevel, hero.UltimateLevel), Is.EqualTo((1, 1, 2, 2)));
            wallet = app.Inventory.Store.Snapshot;
            Assert.That(wallet.QuantityOf("break_pill"), Is.EqualTo(pills - 55));
            Assert.That(wallet.QuantityOf("wushuang_stone"), Is.Zero);
            Assert.That(wallet.QuantityOf("skill_book"), Is.EqualTo(books - 30));
        }

        [UnityTest]
        public IEnumerator AdvancedGrowthUsesFormalPotentialTalentStratagemInheritanceAndBanner()
        {
            VisualElement root = null;
            yield return SignInPreparedRole(SeasonFieldFixture, "http://127.0.0.1:18097", value => root = value);
            var app = LoginSessionState.App;
            string source = app.Config.Generals[3401].Name.Replace('·', '-');
            string target = app.Config.Generals[3102].Name;
            Button HeroCard() => root.Query<Button>(className: "gen-card").ToList()
                .FirstOrDefault(button => button.Q<Label>(className: "gen-card-name")?.text.StartsWith(source) == true);

            Click(root, "btnGenerals");
            yield return WaitUntil(() => HeroCard() != null, "已拥有的继承来源武将未出现在名册");
            Click(HeroCard());
            Click(root, "detailTabPotential");
            yield return WaitUntil(() => FindGrowthButton(root, "训练潜力")?.enabledInHierarchy == true, "资质潜力未读到正式材料和版本");
            Click(FindGrowthButton(root, "训练潜力"));
            yield return WaitUntil(() => app.Growth.Store.Snapshot.Status?.Growth.Hero?.Potential == 1, "潜力没有实际升至 1 级");
            Click(root, "detailTabTalent");
            yield return WaitUntil(() => FindGrowthButton(root, "升级节点")?.enabledInHierarchy == true, "破军首节点未开放");
            Click(FindGrowthButton(root, "升级节点"));
            yield return WaitUntil(() => app.Growth.Store.Snapshot.Status?.Growth.Hero?.Talents.TryGetValue("pojun", out var nodes) == true &&
                nodes[0] == 1, "破军首节点未实际升级");
            Click(root, "detailTabGear");
            yield return WaitUntil(() => GrowthSlot(root, "自由锦囊")?.enabledInHierarchy == true, "战装未显示可用的自由锦囊");
            Click(GrowthSlot(root, "自由锦囊"));
            yield return WaitUntil(() => FindGrowthButton(root, "合成锦囊")?.enabledInHierarchy == true, "持有足额的锦囊碎片时合成仍不可用");
            Click(FindGrowthButton(root, "合成锦囊"));
            Click(root, "heroGrowthConfirm");
            yield return WaitUntil(() => app.Inventory.Store.Snapshot.QuantityOf("stratagem_101") == 1 &&
                FindGrowthButton(root, "装备成品")?.enabledInHierarchy == true, "实际合成成品没有到账");
            Click(FindGrowthButton(root, "装备成品"));
            Click(root, "heroGrowthConfirm");
            yield return WaitUntil(() => app.Growth.Store.Snapshot.Status?.Growth.Hero?.StratagemId == 101, "物化锦囊未绑定到当前武将");
            string instance = app.Growth.Store.Snapshot.Status.Growth.Hero.StratagemInstanceId;
            Assert.That(instance, Is.Not.Empty);

            Click(root, "detailTabRebirth");
            yield return WaitUntil(() => GrowthSlot(root, "继承")?.enabledInHierarchy == true, "重生页未显示继承入口");
            Click(GrowthSlot(root, "继承"));
            yield return WaitUntil(() => GrowthSlot(root, target) != null, "未显示已拥有的继承目标");
            Click(GrowthSlot(root, target));
            Assert.That(FindGrowthButton(root, "确认继承")?.enabledInHierarchy, Is.False);
            Click(FindGrowthButton(root, "预览继承"));
            yield return WaitUntil(() => FindGrowthButton(root, "确认继承")?.enabledInHierarchy == true, "服务端预览未允许继承");
            Click(FindGrowthButton(root, "确认继承"));
            Click(root, "heroGrowthConfirm");
            yield return WaitUntil(() => app.Growth.Store.Snapshot.LastReceipt?.TargetHero?.StratagemInstanceId == instance &&
                app.Growth.Store.Snapshot.Status?.Growth.Hero?.Level == 1, "确认后没有按权威预览迁移同一锦囊和养成");
            Assert.That(app.Growth.Store.Snapshot.LastReceipt.TargetHero.Potential, Is.EqualTo(1));

            Click(root, "worldEmblemBtn");
            Click(root, "worldEmblemBtn");
            var hud = UnityEngine.Object.FindFirstObjectByType<MainCityHudController>();
            yield return WaitUntil(() => !hud.IsSubPageOpen, "完成武将养成后未返回主城");
            TapSeasonBuilding("academy");
            yield return WaitUntil(() => IsUsable(root, "lordGrowthModule_29"), "太学院未显示军旗");
            Click(root, "lordGrowthModule_29");
            yield return WaitUntil(() => IsUsable(root, "lordGrowthAction_ExecuteOperation"), "军旗升星未展示正式绣线价格");
            Click(root, "lordGrowthAction_ExecuteOperation");
            Click(root, "lordGrowthConfirm");
            yield return WaitUntil(() => app.Growth.Store.Snapshot.Status?.Growth.Account.BannerStars == 1 &&
                IsUsable(root, "lordGrowthModule_31"), "军旗没有实际升一星");
            Click(root, "lordGrowthModule_31");
            yield return WaitUntil(() => IsUsable(root, "lordGrowthAction_ExecuteOperation"), "第一件神器收藏解锁不可用");
            Click(root, "lordGrowthAction_ExecuteOperation");
            Click(root, "lordGrowthConfirm");
            yield return WaitUntil(() => app.Growth.Store.Snapshot.Status?.Growth.Account.Artifacts.TryGetValue("lord_artifact_001", out var rank) == true &&
                rank == 1, "神器合成结果未持久化");

            var moduleInputs = new[]
            {
                (13, "升级"), (14, "升级"), (15, "升级"), (16, "升级"), (17, "喂养"), (18, "研习珍宝"),
                (19, "聘请军师"), (19, "任命军师"), (20, "解锁府邸成员"), (20, "提高亲密"),
                (23, "投入功勋章"), (24, "投入研究材料"), (28, "强化主公装备"), (32, "解锁藏品")
            };
            var active = 31;
            foreach (var input in moduleInputs)
            {
                string tab = $"lordGrowthModule_{input.Item1}";
                yield return WaitUntil(() => IsUsable(root, tab), $"主公养成页签 {input.Item1} 未开放");
                if (active != input.Item1)
                {
                    Click(root, tab);
                    active = input.Item1;
                }
                var version = app.Growth.Store.Snapshot.Version;
                yield return ExecuteLordOperation(root, input.Item2);
                yield return WaitUntil(() => app.Growth.Store.Snapshot.Status?.Version > version && IsUsable(root, tab),
                    $"主公养成正式写入未完成 · {input.Item1} {input.Item2}");
            }

            Click(root, "lordGrowthModule_30");
            yield return ExecuteLordOperation(root, "预览炼魂 1 枚");
            yield return WaitUntil(() => !string.IsNullOrEmpty(app.Growth.Store.Snapshot.LastReceipt?.Quote), "炼魂未返回正式预览凭据");
            yield return ExecuteLordOperation(root, "确认炼魂");
            yield return WaitUntil(() => app.Growth.Store.Snapshot.Status?.Growth.Numbers.TryGetValue("30:soul_xp", out long xp) == true && xp > 0,
                "炼魂正式预览确认后未保存经验");
        }

        private static IEnumerator ExecuteLordOperation(VisualElement root, string title)
        {
            Button action = null;
            yield return WaitUntil(() =>
            {
                action = root.Q<VisualElement>("lordGrowthActions")?.Query<Button>().ToList()
                    .FirstOrDefault(button => button.name?.StartsWith("lordGrowthAction_") == true &&
                        button.text.StartsWith(title) && button.enabledInHierarchy);
                return action != null;
            }, $"找不到可用的主公养成操作 · {title}");
            Click(action);
            if (IsUsable(root, "lordGrowthConfirm")) Click(root, "lordGrowthConfirm");
        }

        private static Button GrowthSlot(VisualElement root, string name) => root.Q<VisualElement>("heroGrowthSlots")?
            .Query<Button>().ToList().FirstOrDefault(button => button.Query<Label>().ToList().Any(label => label.text == name));
    }
}
