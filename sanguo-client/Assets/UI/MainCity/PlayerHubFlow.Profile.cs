using System;
using System.Linq;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.Domains.Account;
using Sanguo.UI.PlayerHub.Profile;
using UnityEngine;

namespace Sanguo.UI
{
    internal sealed partial class PlayerHubFlow
    {
        private static readonly GraphicsPreset[] GraphicsChoices =
            { GraphicsPreset.Low, GraphicsPreset.Medium, GraphicsPreset.High };
        private const string ClearDisplayTitle = "__clear_title__";

        public void OpenProfile(LocalPlayerSettings settings, string combatPowerText = null)
        {
            var panel = ProfileSettingsPanel.TryMount(_host);
            if (panel == null)
            {
                _feedback("档案页面资源尚未就绪。");
                return;
            }
            Attach(panel, panel.ShowError, panel.SetPending);

            var character = _app.Config.GetTable("account_home")["character"];
            string renameAsset = (string)character["rename_cost"]["item_id"];
            long renameCost = (long)character["rename_cost"]["quantity"];
            int minimum = (int)character["name_chars"][0];
            int maximum = (int)character["name_chars"][1];
            string defaultAvatar = (string)character["default_avatar"];
            AvatarOptions avatars = null;
            ProfileAppearance appearance = null;
            string legionName = _app.Imperial.Store.Snapshot.Legion?.Name;
            var serviceConfig = _app.Config.GetTable("account_home")["service"];
            bool supportOpen = Uri.TryCreate((string)serviceConfig?["support_url"], UriKind.Absolute, out var support) &&
                support.Scheme == Uri.UriSchemeHttps;

            void Render()
            {
                var role = _app.Account.Store.Snapshot.Status;
                long renameCards = _app.Inventory.Store.Snapshot.QuantityOf(renameAsset);
                var speeds = new PlaybackSpeedChoice[3];
                for (int multiplier = 1; multiplier <= speeds.Length; multiplier++)
                {
                    bool available = settings.SpeedAllowed(multiplier, role);
                    speeds[multiplier - 1] = new PlaybackSpeedChoice
                    {
                        Multiplier = multiplier, IsAvailable = available,
                        LockReason = available ? null : settings.SpeedRequired(multiplier)
                    };
                }

                var options = new ProfileAvatarChoice[avatars?.Options.Count ?? 0];
                string avatar = "初始主公头像";
                Texture2D avatarTexture = null;
                for (int i = 0; i < options.Length; i++)
                {
                    var option = avatars.Options[i];
                    string label = option.Id == defaultAvatar ? "初始主公头像" : "武将头像";
                    if (option.GeneralId.HasValue && _app.Config.Generals.TryGetValue(option.GeneralId.Value, out var general))
                        label = general.Name;
                    bool selected = option.Id == avatars.Avatar;
                    options[i] = new ProfileAvatarChoice { Id = option.Id, Label = label, IsSelected = selected };
                    if (selected)
                    {
                        avatar = label;
                        if (option.GeneralId.HasValue)
                            avatarTexture = Sanguo.App.HotUpdate.HotUpdateAssetProvider.LoadTexture($"GeneralPortraits/avatar_{option.GeneralId.Value}");
                    }
                }
                panel.Show(new ProfileSettingsViewState
                {
                    Profile = role == null ? null : new ProfileViewState
                    {
                        Nickname = role.Nickname, AvatarLabel = avatar, AvatarTexture = avatarTexture, AvatarOptions = options, RoleLevel = role.Level,
                        AccountExperience = role.AccountExperience, NextLevelAt = role.NextLevelAt,
                        VipLevel = role.VipLevel, LegionName = legionName, CombatPowerText = combatPowerText,
                        AvatarFrameName = appearance?.Frames.FirstOrDefault(option => option.Id == appearance.FrameId)?.Name,
                        DisplayTitle = appearance?.Titles.FirstOrDefault(option => option.Id == appearance.TitleId)?.Name,
                        CanOpenAppearance = appearance != null,
                        MinimumNicknameLength = minimum, MaximumNicknameLength = maximum,
                        RenameCardCount = renameCards, RenameCardCost = renameCost, CanRename = renameCards >= renameCost,
                        RenameUnavailableReason = renameCards >= renameCost ? null : "改名卡不足",
                        CanRedeemCdk = true, CanLogout = true
                    },
                    Settings = new LocalSettingsViewState
                    {
                        Current = SettingsValues(settings.Current, settings.EffectiveSpeed(role)),
                        Defaults = SettingsValues(settings.Defaults, settings.Defaults.PlaybackSpeed),
                        GraphicsChoices = GraphicsChoices, PlaybackSpeeds = speeds, CanSave = true,
                        MusicEnabled = settings.MusicEnabled, EffectsEnabled = settings.EffectsEnabled,
                        ShowWindowSizeOptions = LocalPlayerSettings.IsDesktopPlatform, WindowMode = settings.WindowMode
                    },
                    CanOpenSupport = supportOpen
                });
            }

            panel.CloseRequested += Close;
            panel.RetryRequested += Retry;
            panel.SupportRequested += () => { if (supportOpen) Application.OpenURL(support.AbsoluteUri); };
            panel.AppearanceRequested += () => OpenProfileAppearance(settings, combatPowerText);
            panel.CdkRedeemRequested += code =>
            {
                string trimmed = (code ?? string.Empty).Trim();
                if (string.IsNullOrEmpty(trimmed)) return;
                const string message = "CDK 礼包兑换通道暂未开放，敬请期待。";
                panel.SetCdkStatus(message);
                _feedback(message);
            };
            panel.LogoutRequested += () =>
            {
                Close();
                LoginSessionState.SignOut();
            };
            panel.MusicToggleRequested += enabled =>
            {
                settings.SetMusicEnabled(enabled);
                Render();
                _feedback(enabled ? "已开启背景音乐。" : "已关闭背景音乐。");
            };
            panel.EffectsToggleRequested += enabled =>
            {
                settings.SetEffectsEnabled(enabled);
                Render();
                _feedback(enabled ? "已开启背景音效。" : "已关闭背景音效。");
            };
            panel.WindowModeRequested += mode =>
            {
                settings.SetWindowMode(mode);
                Render();
                string label = mode switch
                {
                    DesktopWindowMode.Windowed1280x720 => "1280×720 窗口",
                    DesktopWindowMode.Windowed1600x900 => "1600×900 窗口",
                    DesktopWindowMode.Windowed1920x1080 => "1920×1080 窗口",
                    _ => "全屏模式"
                };
                _feedback($"已切换为 {label}。");
            };
            panel.AvatarRequested += avatar =>
            {
                string id = _app.NewRequestId();
                Run(async token =>
                {
                    await _app.Account.SetAvatarAsync(avatar, id, token);
                    avatars = await _app.Account.GetAvatarsAsync(token);
                    Render();
                    _feedback("头像已更新。");
                });
            };
            panel.RenameRequested += nickname =>
            {
                string id = _app.NewRequestId();
                Run(async token =>
                {
                    var role = await _app.Account.RenameAsync(nickname, id, token);
                    await _app.Inventory.RefreshAsync(token);
                    Render();
                    _feedback($"昵称已更新为「{role.Nickname}」。");
                });
            };
            panel.SaveSettingsRequested += values =>
            {
                if (!settings.SpeedAllowed(values.PlaybackSpeed, _app.Account.Store.Snapshot.Status))
                {
                    _feedback(settings.SpeedRequired(values.PlaybackSpeed));
                    return;
                }
                settings.Save(new PlayerPreferences(values.MasterVolume, values.MusicVolume, values.EffectsVolume,
                    (PlayerGraphics)values.Graphics, values.PlaybackSpeed));
                Render();
                _feedback("本机设置已保存。");
            };
            Render();
            Run(async token =>
            {
                var accountTask = TryRefreshAccountAsync(token);
                var inventoryTask = TryRefreshInventoryAsync(token);
                var choices = TryFetchAvatarsAsync(token);
                var profile = TryFetchAppearanceAsync(token);
                var legionTask = TryFetchLegionNameAsync(token);
                await Task.WhenAll(accountTask, inventoryTask, choices, profile, legionTask);
                avatars = choices.Result;
                appearance = profile.Result;
                legionName = legionTask.Result ?? _app.Imperial.Store.Snapshot.Legion?.Name;
                Render();
                if (accountTask.Result != null && _app.Account.Store.Snapshot.Status == null)
                {
                    throw accountTask.Result;
                }
            });
        }

        private async Task<Exception> TryRefreshAccountAsync(CancellationToken token)
        {
            try
            {
                await _app.Account.RefreshAsync(token);
                return null;
            }
            catch (Exception ex) when (!(ex is OperationCanceledException))
            {
                return ex;
            }
        }

        private async Task TryRefreshInventoryAsync(CancellationToken token)
        {
            try { await _app.Inventory.RefreshAsync(token); }
            catch (Exception ex) when (!(ex is OperationCanceledException)) { }
        }

        private async Task<AvatarOptions> TryFetchAvatarsAsync(CancellationToken token)
        {
            try { return await _app.Account.GetAvatarsAsync(token); }
            catch { return null; }
        }

        private async Task<ProfileAppearance> TryFetchAppearanceAsync(CancellationToken token)
        {
            try { return await _app.Account.RefreshAppearanceIfAvailableAsync(token); }
            catch { return _app.Account.Appearance; }
        }

        private async Task<string> TryFetchLegionNameAsync(CancellationToken token)
        {
            try
            {
                var status = await _app.Imperial.StatusAsync(token);
                return status?.Legion?.Name;
            }
            catch
            {
                return _app.Imperial.Store.Snapshot.Legion?.Name;
            }
        }

        private void OpenProfileAppearance(LocalPlayerSettings settings, string combatPowerText)
        {
            var panel = ProfileAppearancePanel.TryMount(_host);
            if (panel == null) { _feedback("个人外观页面资源尚未就绪。"); return; }
            Attach(panel, panel.ShowError, panel.SetPending);
            var service = _app.Account;
            string receipt = null;
            async Task Refresh(CancellationToken token)
            {
                var state = await service.GetAppearanceAsync(token);
                var frames = state.Frames.Select(option => AppearanceChoice(option, state.FrameId)).ToArray();
                var titles = state.Titles.Where(option => !string.IsNullOrEmpty(option.Id))
                    .Select(option => AppearanceChoice(option, state.TitleId)).ToList();
                titles.Insert(0, new ProfileAppearanceChoice { Id = ClearDisplayTitle, Label = "隐藏展示称号",
                    IsEquipped = string.IsNullOrEmpty(state.TitleId), CanEquip = true });
                panel.Show(new ProfileAppearanceViewState
                {
                    Nickname = service.Store.Snapshot.Status?.Nickname, Frames = frames, Titles = titles,
                    FrameStatusText = receipt, TitleStatusText = receipt, AvatarLabel = "主公头像"
                });
            }
            void Change(string frame, string title)
            {
                var id = _app.NewRequestId();
                Run(async token =>
                {
                    await service.SetAppearanceAsync(frame, title, id, token);
                    receipt = "角色外观已保存";
                    await Refresh(token);
                });
            }
            panel.CloseRequested += () => OpenProfile(settings, combatPowerText);
            panel.RetryRequested += Retry;
            panel.AvatarFrameRequested += frame => Change(frame, null);
            panel.TitleRequested += title => Change(null, title == ClearDisplayTitle ? string.Empty : title);
            panel.ShowLoading();
            Run(Refresh);
        }

        private static ProfileAppearanceChoice AppearanceChoice(ProfileAppearanceOption option, string equipped) => new ProfileAppearanceChoice
        {
            Id = option.Id, Label = option.Name, Description = option.Condition,
            LockReason = option.Unlocked ? null : option.Condition, IsEquipped = option.Id == equipped, CanEquip = option.Unlocked
        };

        private static LocalSettingsValues SettingsValues(PlayerPreferences values, int speed) =>
            new LocalSettingsValues(values.MasterVolume, values.MusicVolume, values.EffectsVolume,
                (GraphicsPreset)values.Graphics, speed);
    }
}
