using System;
using Sanguo.Config;
using Sanguo.Domains.Account;
using Sanguo.UI.PlayerHub.Profile;
using UnityEngine;

namespace Sanguo.UI
{
    internal enum PlayerGraphics { Low, Medium, High }

    internal readonly struct PlayerPreferences
    {
        public PlayerPreferences(float master, float music, float effects, PlayerGraphics graphics, int speed)
        {
            MasterVolume = master;
            MusicVolume = music;
            EffectsVolume = effects;
            Graphics = graphics;
            PlaybackSpeed = speed;
        }

        public float MasterVolume { get; }
        public float MusicVolume { get; }
        public float EffectsVolume { get; }
        public PlayerGraphics Graphics { get; }
        public int PlaybackSpeed { get; }
    }

    internal sealed class LocalPlayerSettings
    {
        private const string Master = "sanguo_settings_master_v1";
        private const string Music = "sanguo_settings_music_v1";
        private const string Effects = "sanguo_settings_effects_v1";
        private const string Graphics = "sanguo_settings_graphics_v1";
        private const string Speed = "sanguo_settings_speed_v1";
        private const string Muted = "sanguo_settings_muted_v1";
        private const string MusicEnabledKey = "sanguo_settings_music_enabled_v1";
        private const string EffectsEnabledKey = "sanguo_settings_effects_enabled_v1";
        private const string WindowModeKey = "sanguo_settings_window_mode_v1";

        private readonly int _doubleStage;
        private readonly int _tripleLevel;
        private readonly int _tripleVip;
        private readonly int _skipLevel;
        private readonly int _skipVip;
        private readonly int _skipDelay;

        public LocalPlayerSettings(ConfigRepository config)
        {
            var settings = config.GetTable("account_home")["settings"];
            var playback = settings["playback"];
            _doubleStage = (int)playback["two_x_clear_stage"];
            _tripleLevel = (int)playback["three_x_any"]["account_level"];
            _tripleVip = (int)playback["three_x_any"]["vip_level"];
            _skipLevel = (int)playback["pvp_skip_immediate_any"]["account_level"];
            _skipVip = (int)playback["pvp_skip_immediate_any"]["vip_level"];
            _skipDelay = (int)playback["pvp_skip_default_seconds"];

            var quality = (string)settings["default_graphics"] switch
            {
                "low" => PlayerGraphics.Low,
                "high" => PlayerGraphics.High,
                _ => PlayerGraphics.Medium
            };
            Defaults = new PlayerPreferences((float)settings["master_volume_default"],
                (float)settings["music_volume_default"], (float)settings["effects_volume_default"],
                quality, (int)settings["combat_speed_default"]);
            Current = Validate(new PlayerPreferences(PlayerPrefs.GetFloat(Master, Defaults.MasterVolume),
                PlayerPrefs.GetFloat(Music, Defaults.MusicVolume), PlayerPrefs.GetFloat(Effects, Defaults.EffectsVolume),
                (PlayerGraphics)PlayerPrefs.GetInt(Graphics, (int)Defaults.Graphics),
                PlayerPrefs.GetInt(Speed, Defaults.PlaybackSpeed)));
            bool defaultAudioOn = !IsMuted;
            MusicEnabled = PlayerPrefs.GetInt(MusicEnabledKey, defaultAudioOn ? 1 : 0) == 1;
            EffectsEnabled = PlayerPrefs.GetInt(EffectsEnabledKey, defaultAudioOn ? 1 : 0) == 1;
            WindowMode = ReadSavedWindowMode();
        }

        public PlayerPreferences Defaults { get; }
        public PlayerPreferences Current { get; private set; }
        public bool MusicEnabled { get; private set; }
        public bool EffectsEnabled { get; private set; }
        public DesktopWindowMode WindowMode { get; private set; }
        public static bool IsDesktopPlatform =>
            Application.platform is RuntimePlatform.WindowsPlayer or RuntimePlatform.OSXPlayer or RuntimePlatform.LinuxPlayer
                or RuntimePlatform.WindowsEditor or RuntimePlatform.OSXEditor or RuntimePlatform.LinuxEditor;
        public static bool IsMuted => PlayerPrefs.GetInt(Muted, 0) == 1;

        public static void SetMuted(bool muted)
        {
            PlayerPrefs.SetInt(Muted, muted ? 1 : 0);
            PlayerPrefs.Save();
            AudioListener.volume = muted ? 0f : Mathf.Clamp01(PlayerPrefs.GetFloat(Master, 0.8f));
        }

        public void SetMusicEnabled(bool enabled)
        {
            MusicEnabled = enabled;
            PlayerPrefs.SetInt(MusicEnabledKey, enabled ? 1 : 0);
            SyncAudioMuteFromToggles();
            PlayerPrefs.Save();
            Apply();
        }

        public void SetEffectsEnabled(bool enabled)
        {
            EffectsEnabled = enabled;
            PlayerPrefs.SetInt(EffectsEnabledKey, enabled ? 1 : 0);
            SyncAudioMuteFromToggles();
            PlayerPrefs.Save();
            Apply();
        }

        public void SetWindowMode(DesktopWindowMode mode)
        {
            WindowMode = mode;
            PlayerPrefs.SetInt(WindowModeKey, (int)mode);
            PlayerPrefs.Save();
            ApplyWindowMode(mode);
        }

        private void SyncAudioMuteFromToggles()
        {
            bool allMuted = !MusicEnabled && !EffectsEnabled;
            PlayerPrefs.SetInt(Muted, allMuted ? 1 : 0);
        }

        private static DesktopWindowMode ReadSavedWindowMode()
        {
            if (PlayerPrefs.HasKey(WindowModeKey))
            {
                int raw = PlayerPrefs.GetInt(WindowModeKey, (int)DesktopWindowMode.Windowed1600x900);
                if (Enum.IsDefined(typeof(DesktopWindowMode), raw)) return (DesktopWindowMode)raw;
            }
            if (Screen.fullScreenMode != FullScreenMode.Windowed) return DesktopWindowMode.FullScreen;
            if (Screen.width <= 1360) return DesktopWindowMode.Windowed1280x720;
            if (Screen.width >= 1860) return DesktopWindowMode.Windowed1920x1080;
            return DesktopWindowMode.Windowed1600x900;
        }

        private static void ApplyWindowMode(DesktopWindowMode mode)
        {
            if (Application.isEditor || !IsDesktopPlatform) return;
            switch (mode)
            {
                case DesktopWindowMode.Windowed1280x720:
                    Screen.SetResolution(1280, 720, FullScreenMode.Windowed);
                    break;
                case DesktopWindowMode.Windowed1600x900:
                    Screen.SetResolution(1600, 900, FullScreenMode.Windowed);
                    break;
                case DesktopWindowMode.Windowed1920x1080:
                    Screen.SetResolution(1920, 1080, FullScreenMode.Windowed);
                    break;
                case DesktopWindowMode.FullScreen:
                    var desktop = Screen.currentResolution;
                    int width = desktop.width > 0 ? desktop.width : 1920;
                    int height = desktop.height > 0 ? desktop.height : 1080;
                    Screen.SetResolution(width, height, FullScreenMode.FullScreenWindow);
                    break;
            }
        }

        public bool SpeedAllowed(int speed, AccountStatus role) => speed switch
        {
            1 => true,
            2 => role?.MainClears >= _doubleStage,
            3 => role?.Level >= _tripleLevel || role?.VipLevel >= _tripleVip,
            _ => false
        };

        public string SpeedRequired(int speed) => speed switch
        {
            2 => $"主线通关 {_doubleStage} 关解锁",
            3 => $"主公 Lv.{_tripleLevel} 或 VIP{_tripleVip} 解锁",
            _ => string.Empty
        };

        public bool CanSkipPvp(double elapsed, AccountStatus role) =>
            elapsed >= _skipDelay || role?.Level >= _skipLevel || role?.VipLevel >= _skipVip;

        public int EffectiveSpeed(AccountStatus role) => SpeedAllowed(Current.PlaybackSpeed, role) ? Current.PlaybackSpeed : 1;

        public void Save(PlayerPreferences preferences)
        {
            Current = Validate(preferences);
            PlayerPrefs.SetFloat(Master, Current.MasterVolume);
            PlayerPrefs.SetFloat(Music, Current.MusicVolume);
            PlayerPrefs.SetFloat(Effects, Current.EffectsVolume);
            PlayerPrefs.SetInt(Graphics, (int)Current.Graphics);
            PlayerPrefs.SetInt(Speed, Current.PlaybackSpeed);
            PlayerPrefs.Save();
            Apply();
        }

        public void Apply()
        {
            bool effectiveMuted = IsMuted || (!MusicEnabled && !EffectsEnabled);
            AudioListener.volume = effectiveMuted ? 0f : Current.MasterVolume;
            string name = Current.Graphics switch
            {
                PlayerGraphics.Low => "Low",
                PlayerGraphics.High => "High",
                _ => "Medium"
            };
            int index = Array.IndexOf(QualitySettings.names, name);
            if (index >= 0 && index != QualitySettings.GetQualityLevel())
                QualitySettings.SetQualityLevel(index, true);
            if (PlayerPrefs.HasKey(WindowModeKey)) ApplyWindowMode(WindowMode);
        }

        private PlayerPreferences Validate(PlayerPreferences value)
        {
            static float Volume(float candidate, float fallback) =>
                float.IsNaN(candidate) || float.IsInfinity(candidate) ? fallback : Mathf.Clamp01(candidate);

            return new PlayerPreferences(Volume(value.MasterVolume, Defaults.MasterVolume),
                Volume(value.MusicVolume, Defaults.MusicVolume), Volume(value.EffectsVolume, Defaults.EffectsVolume),
                value.Graphics is PlayerGraphics.Low or PlayerGraphics.Medium or PlayerGraphics.High ? value.Graphics : Defaults.Graphics,
                value.PlaybackSpeed is >= 1 and <= 3 ? value.PlaybackSpeed : Defaults.PlaybackSpeed);
        }
    }
}
