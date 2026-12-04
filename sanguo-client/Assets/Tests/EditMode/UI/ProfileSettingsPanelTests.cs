using System.Linq;
using NUnit.Framework;
using Sanguo.UI.PlayerHub.Profile;
using UnityEngine.UIElements;

namespace Sanguo.Tests.UI
{
    public sealed class ProfileSettingsPanelTests
    {
        [Test]
        public void ProfileShowsServerNicknameUntilRefreshedAfterAnEdit()
        {
            var host = new VisualElement();
            using var panel = ProfileSettingsPanel.TryMount(host);
            Assert.That(panel, Is.Not.Null);
            panel.Show(new ProfileSettingsViewState
            {
                Profile = new ProfileViewState
                {
                    Nickname = "旧日清风", AvatarLabel = "武官头像", RoleLevel = 18,
                    RenameCardCount = 2, RenameCardCost = 1, CanRename = true,
                    MinimumNicknameLength = 2, MaximumNicknameLength = 12,
                },
            });

            var nickname = host.Q<Label>("profileCurrentNickname");
            var draft = host.Q<TextField>("profileRenameInput");
            Assert.That(nickname.text, Does.Contain("旧日清风"));
            Assert.That(host.Q<Label>("profileAvatarLabel").text, Does.Contain("武官头像"));
            Assert.That(host.Q<Label>("profileLevel").text, Does.Contain("18"));

            draft.value = "新日清风";
            panel.ShowError("昵称已被占用");
            Assert.That(nickname.text, Does.Contain("旧日清风"));
            Assert.That(draft.value, Is.EqualTo("新日清风"));

            panel.Show(new ProfileSettingsViewState
            {
                Profile = new ProfileViewState
                {
                    Nickname = "秋日清风", AvatarLabel = "武官头像", RoleLevel = 18,
                    RenameCardCount = 0, RenameCardCost = 1, CanRename = false,
                },
            });
            Assert.That(host.Q<Label>("profileCurrentNickname").text, Does.Contain("秋日清风"));
            Assert.That(host.Q<Button>("profileRenameButton").enabledSelf, Is.False);
        }

        [Test]
        public void AvatarPickerUsesOnlyActualChoicesAndDisablesTheCurrentAvatar()
        {
            var host = new VisualElement();
            using var panel = ProfileSettingsPanel.TryMount(host);
            Assert.That(panel, Is.Not.Null);
            var current = new ProfileAvatarChoice { Id = "officer", Label = "武官头像", IsSelected = true };
            var available = new ProfileAvatarChoice { Id = "general_3401", Label = "刘备头像" };
            panel.Show(new ProfileSettingsViewState
            {
                Profile = new ProfileViewState
                {
                    Nickname = "江左清风", AvatarLabel = current.Label, RoleLevel = 6,
                    AvatarOptions = new[] { current, available },
                },
            });
            var list = host.Q<ListView>("profileAvatarList");
            var confirm = host.Q<Button>("profileAvatarApplyButton");
            Assert.That(list.itemsSource.Count, Is.EqualTo(2));
            Assert.That(confirm.enabledSelf, Is.False);

            panel.Show(new ProfileSettingsViewState
            {
                Profile = new ProfileViewState
                {
                    Nickname = "江左清风", AvatarLabel = current.Label, RoleLevel = 6,
                    AvatarOptions = new[] { current },
                },
            });
            Assert.That(list.itemsSource.Count, Is.EqualTo(1));
            Assert.That(confirm.enabledSelf, Is.False);
            Assert.That(host.Q<Label>("profileAvatarLabel").text, Is.EqualTo("武官头像"));
        }

        [Test]
        public void SettingsLoadActualValuesAndExposeLockedPlaybackInsteadOfSavingIt()
        {
            var host = new VisualElement();
            using var panel = ProfileSettingsPanel.TryMount(host);
            Assert.That(panel, Is.Not.Null);
            panel.Show(new ProfileSettingsViewState
            {
                Settings = new LocalSettingsViewState
                {
                    Current = new LocalSettingsValues(.55f, .35f, .85f, GraphicsPreset.Medium, 1),
                    Defaults = new LocalSettingsValues(.8f, .7f, .8f, GraphicsPreset.Medium, 1),
                    GraphicsChoices = new[] { GraphicsPreset.Low, GraphicsPreset.Medium, GraphicsPreset.High },
                    PlaybackSpeeds = new[]
                    {
                        new PlaybackSpeedChoice { Multiplier = 1, IsAvailable = true },
                        new PlaybackSpeedChoice { Multiplier = 2, LockReason = "通关主线第3关" },
                        new PlaybackSpeedChoice { Multiplier = 3, LockReason = "主公15级或贵族2" },
                    },
                    CanSave = true,
                },
            });
            panel.SelectTab(ProfileSettingsTab.Settings);

            Assert.That(host.Q<Slider>("profileMasterVolume").value, Is.EqualTo(.55f));
            Assert.That(host.Q<Slider>("profileMusicVolume").value, Is.EqualTo(.35f));
            Assert.That(host.Q<Slider>("profileEffectsVolume").value, Is.EqualTo(.85f));
            Assert.That(host.Q<Button>("profileSaveButton").enabledSelf, Is.False);

            var speed = host.Query<Button>().ToList().First(button => button.text.StartsWith("2"));
            Assert.That(speed.enabledSelf, Is.False);
            bool explainsLock = speed.tooltip?.Contains("通关主线第3关") == true ||
                                host.Query<Label>().ToList().Any(label => label.text?.Contains("通关主线第3关") == true);
            Assert.That(explainsLock, Is.True);
        }

        [Test]
        public void ProfileDisplaysCombatPowerExperienceVipLegionAndOnlyTwoTabsWithoutWorldBuff()
        {
            var host = new VisualElement();
            using var panel = ProfileSettingsPanel.TryMount(host);
            Assert.That(panel, Is.Not.Null);

            bool logoutCalled = false;
            string redeemedCdk = null;
            panel.LogoutRequested += () => logoutCalled = true;
            panel.CdkRedeemRequested += code => redeemedCdk = code;

            panel.Show(new ProfileSettingsViewState
            {
                Profile = new ProfileViewState
                {
                    Nickname = "汉室主公",
                    AvatarLabel = "主公头像",
                    RoleLevel = 25,
                    AccountExperience = 1679,
                    NextLevelAt = 5000,
                    VipLevel = 5,
                    LegionName = "大汉龙骧",
                    CombatPowerText = "13807万",
                    CanRedeemCdk = true,
                    CanLogout = true
                },
                Settings = new LocalSettingsViewState
                {
                    Current = new LocalSettingsValues(.8f, .7f, .8f, GraphicsPreset.Medium, 1),
                    Defaults = new LocalSettingsValues(.8f, .7f, .8f, GraphicsPreset.Medium, 1),
                    GraphicsChoices = new[] { GraphicsPreset.Low, GraphicsPreset.Medium, GraphicsPreset.High },
                    PlaybackSpeeds = new[] { new PlaybackSpeedChoice { Multiplier = 1, IsAvailable = true } },
                    CanSave = true,
                    MusicEnabled = true,
                    EffectsEnabled = false,
                    ShowWindowSizeOptions = false,
                    WindowMode = DesktopWindowMode.Windowed1600x900
                }
            });

            var tabButtons = host.Query<Button>(className: "player-hub-tab").ToList();
            Assert.That(tabButtons.Count, Is.EqualTo(2));
            Assert.That(tabButtons.Any(b => b.text.Contains("世界加成")), Is.False);
            Assert.That(host.Q<Label>("profileCombatPower").text, Is.EqualTo("13807万"));
            Assert.That(host.Q<Label>("profileExperience").text, Is.EqualTo("1,679 / 5,000"));
            Assert.That(host.Q<Label>("profileVipLevel").text, Is.EqualTo("贵族 5"));
            Assert.That(host.Q<Label>("profileLegionName").text, Is.EqualTo("大汉龙骧"));

            // 移动端/APK 不显示窗口大小配置
            panel.SelectTab(ProfileSettingsTab.Settings);
            Assert.That(host.Q<VisualElement>("profileWindowSizeSection").style.display.value, Is.EqualTo(DisplayStyle.None));

            // 电脑端显示窗口大小配置
            panel.Show(new ProfileSettingsViewState
            {
                Profile = new ProfileViewState { Nickname = "汉室主公", RoleLevel = 25 },
                Settings = new LocalSettingsViewState
                {
                    Current = new LocalSettingsValues(.8f, .7f, .8f, GraphicsPreset.Medium, 1),
                    Defaults = new LocalSettingsValues(.8f, .7f, .8f, GraphicsPreset.Medium, 1),
                    GraphicsChoices = new[] { GraphicsPreset.Low, GraphicsPreset.Medium, GraphicsPreset.High },
                    PlaybackSpeeds = new[] { new PlaybackSpeedChoice { Multiplier = 1, IsAvailable = true } },
                    CanSave = true,
                    ShowWindowSizeOptions = true,
                    WindowMode = DesktopWindowMode.Windowed1600x900
                }
            });
            Assert.That(host.Q<VisualElement>("profileWindowSizeSection").style.display.value, Is.EqualTo(DisplayStyle.Flex));
            Assert.That(logoutCalled, Is.False);
            Assert.That(redeemedCdk, Is.Null);
        }
    }
}
