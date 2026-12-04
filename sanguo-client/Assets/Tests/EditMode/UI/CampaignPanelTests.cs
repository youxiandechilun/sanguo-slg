using NUnit.Framework;
using Sanguo.UI.Campaign;
using UnityEditor;
using UnityEngine.UIElements;

namespace Sanguo.Tests.UI
{
    public sealed class CampaignPanelTests
    {
        [Test]
        public void RealTemplateBindsStageOnboardingFormationReplayAndSettlement()
        {
            var host = new VisualElement();
            var existing = new VisualElement();
            host.Add(existing);

            using var panel = CampaignPanel.TryMount(host);
            Assert.That(panel, Is.Not.Null);
            Assert.That(panel.PlaybackField, Is.Not.Null);

            panel.ShowStage(new CampaignStageViewState(1, "桃园初战", "前往桃园", "体力 5", "铜钱", 0, false, false));
            panel.SetOnboardingActions(true, false);
            panel.SetStageReplayAvailable(true);

            Assert.That(host.Q<Label>("panelTitle").text, Is.EqualTo("桃园初战"));
            Assert.That(host.Q<Button>("formationButton").enabledSelf, Is.False);
            Assert.That(host.Q<Button>("stageReplayButton").enabledSelf, Is.True);
            Assert.That(host.Q<Button>("skipTrialButton").enabledSelf, Is.True);
            Assert.That(host.Q<Button>("recruitStarterButton").enabledSelf, Is.False);
            Assert.That(panel.PlaybackField.style.display.value, Is.EqualTo(DisplayStyle.None));

            panel.ShowFormation(new CampaignFormationViewState(
                "主线布阵", new[] { new CampaignFormationSlot(1, 3, 44) },
                new[] { new CampaignFormationHero(44, "刘备", "枪兵") }, true, true));
            Assert.That(host.Q<VisualElement>("formationSlots").childCount, Is.EqualTo(1));
            panel.SetPending(true);
            Assert.That(host.Q<Button>("fightButton").enabledSelf, Is.False);
            panel.SetPending(false);
            Assert.That(host.Q<Button>("fightButton").enabledSelf, Is.True);

            panel.ShowPlayback(new CampaignPlaybackViewState("桃园初战", 3, 10, false, "1×", false));
            Assert.That(panel.PlaybackField.style.display.value, Is.Not.EqualTo(DisplayStyle.None));
            Assert.That(host.Q<ProgressBar>("playbackProgress").value, Is.EqualTo(3));
            Assert.That(host.Q<Button>("skipButton").enabledSelf, Is.False);
            panel.ShowUnitFrame(0, "刘备", 0, true, 0.4f, 0.5f, 20);
            var units = host.Q<VisualElement>("playbackUnits");
            Assert.That(units.childCount, Is.EqualTo(1));
            panel.ClearUnits();
            Assert.That(units[0].style.visibility.value, Is.EqualTo(Visibility.Hidden));
            panel.ShowUnitFrame(0, "刘备", 0, true, 0.6f, 0.5f, 18);
            Assert.That(units.childCount, Is.EqualTo(1));

            panel.ShowSettlement(new CampaignSettlementViewState(
                "桃园初战", CampaignBattleOutcome.Victory, "首通",
                new[] { new CampaignRewardViewData("铜钱", 20) }, true));
            Assert.That(panel.PlaybackField.style.display.value, Is.EqualTo(DisplayStyle.None));
            Assert.That(host.Q<VisualElement>("settlementArt").ClassListContains("campaign-settlement-art--victory"), Is.True);
            Assert.That(host.Q<VisualElement>("settlementRewards").Q<Label>().text, Does.Contain("铜钱"));

            panel.Dispose();
            Assert.That(host.childCount, Is.EqualTo(1));
            Assert.That(host[0], Is.SameAs(existing));
        }

        [Test]
        public void TutorialActionsShowCurrentAvailabilityInStageAndFormation()
        {
            var host = new VisualElement();
            using var panel = CampaignPanel.TryMount(host);
            Assert.That(panel, Is.Not.Null);
            panel.ShowStage(new CampaignStageViewState(1, "桃园初战", "", "", "", 0, true, false));
            panel.SetOnboardingActions(true, false);
            panel.SetTutorialActions(true, true, false);

            Assert.That(host.Q<Button>("trialButton").enabledSelf, Is.True);
            Assert.That(host.Q<Button>("guidedTenButton").enabledSelf, Is.True);
            Assert.That(host.Q<Button>("skipTrialButton").enabledSelf, Is.True);
            Assert.That(host.Q<Button>("igniteButton").style.display.value, Is.EqualTo(DisplayStyle.None));

            panel.ShowFormation(new CampaignFormationViewState(
                "火烧关隘", new[] { new CampaignFormationSlot(1, 3, 44) },
                new[] { new CampaignFormationHero(44, "刘备", "枪兵") }, true, true));
            panel.SetTutorialActions(false, false, true);

            var ignition = host.Q<Button>("igniteButton");
            Assert.That(ignition.enabledSelf, Is.True);
            Assert.That(ignition.style.display.value, Is.Not.EqualTo(DisplayStyle.None));
            Assert.That(host.Q<Button>("skipTrialButton").style.display.value, Is.EqualTo(DisplayStyle.None));
            panel.SetPending(true);
            Assert.That(ignition.enabledSelf, Is.False);
            Assert.That(host.Q<Button>("fightButton").enabledSelf, Is.False);
        }

        [Test]
        public void SweepRequiresAThreeStarStageAndActualAvailability()
        {
            var host = new VisualElement();
            using var panel = CampaignPanel.TryMount(host);
            Assert.That(panel, Is.Not.Null);
            panel.ShowStage(new CampaignStageViewState(1, "桃园初战", "", "", "", 2, true, true));
            panel.SetStageSweepAvailable(true);
            var sweep = host.Q<Button>("stageSweepButton");
            Assert.That(sweep.style.display.value, Is.EqualTo(DisplayStyle.None));

            panel.ShowStage(new CampaignStageViewState(1, "桃园初战", "", "", "", 3, true, true));
            Assert.That(sweep.style.display.value, Is.Not.EqualTo(DisplayStyle.None));
            Assert.That(sweep.enabledSelf, Is.True);
            panel.SetPending(true);
            Assert.That(sweep.enabledSelf, Is.False);
            panel.SetPending(false);
            panel.SetStageSweepAvailable(false);
            Assert.That(sweep.style.display.value, Is.EqualTo(DisplayStyle.None));
        }

        [TestCase("VictorySeal.jpg", 1024, 1024, 512)]
        [TestCase("BattlefieldBackdrop.jpg", 1376, 768, 2048)]
        public void CampaignArtworkUsesConstrainedTextureImport(string file, int width, int height, int maxSize)
        {
            var path = $"Assets/UI/Campaign/Art/{file}";
            Assert.That(AssetImporter.GetAtPath(path), Is.TypeOf<TextureImporter>());
            var importer = (TextureImporter)AssetImporter.GetAtPath(path);
            importer.GetSourceTextureWidthAndHeight(out int sourceWidth, out int sourceHeight);
            Assert.That((sourceWidth, sourceHeight), Is.EqualTo((width, height)));
            Assert.That(importer.maxTextureSize, Is.EqualTo(maxSize));
            Assert.That(importer.isReadable, Is.False);
            Assert.That(importer.mipmapEnabled, Is.False);
        }
    }
}
