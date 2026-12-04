// Assets/UI/PlayerHub/Profile/ProfileSettingsTypes.cs
using System.Collections.Generic;
using UnityEngine;

namespace Sanguo.UI.PlayerHub.Profile
{
    public enum ProfileSettingsTab
    {
        Profile,
        Settings
    }

    public enum GraphicsPreset
    {
        Low,
        Medium,
        High
    }

    public enum DesktopWindowMode
    {
        Windowed1280x720,
        Windowed1600x900,
        Windowed1920x1080,
        FullScreen
    }

    public readonly struct LocalSettingsValues
    {
        public LocalSettingsValues(
            float masterVolume,
            float musicVolume,
            float effectsVolume,
            GraphicsPreset graphics,
            int playbackSpeed)
        {
            MasterVolume = masterVolume;
            MusicVolume = musicVolume;
            EffectsVolume = effectsVolume;
            Graphics = graphics;
            PlaybackSpeed = playbackSpeed;
        }

        public float MasterVolume { get; }
        public float MusicVolume { get; }
        public float EffectsVolume { get; }
        public GraphicsPreset Graphics { get; }
        public int PlaybackSpeed { get; }
    }

    public class ProfileSettingsViewState
    {
        public ProfileViewState Profile { get; set; }
        public LocalSettingsViewState Settings { get; set; }
        public bool CanOpenSupport { get; set; }
        public string SupportStatusText { get; set; }
    }

    public class ProfileAvatarChoice
    {
        public string Id { get; set; }
        public string Label { get; set; }
        public Texture2D Texture { get; set; }
        public bool IsSelected { get; set; }
    }

    public class ProfileViewState
    {
        public string Nickname { get; set; }
        public string AvatarLabel { get; set; }
        public Texture2D AvatarTexture { get; set; }
        public System.Collections.Generic.IReadOnlyList<ProfileAvatarChoice> AvatarOptions { get; set; }
        public string AvatarFrameName { get; set; }
        public string DisplayTitle { get; set; }
        public bool CanOpenAppearance { get; set; }
        public int RoleLevel { get; set; }
        public long AccountExperience { get; set; }
        public long? NextLevelAt { get; set; }
        public int VipLevel { get; set; }
        public string LegionName { get; set; }
        public string CombatPowerText { get; set; }
        public bool CanRedeemCdk { get; set; } = true;
        public bool CanLogout { get; set; } = true;
        public int MinimumNicknameLength { get; set; }
        public int MaximumNicknameLength { get; set; }
        public long RenameCardCount { get; set; }
        public long RenameCardCost { get; set; }
        public bool CanRename { get; set; }
        public string RenameUnavailableReason { get; set; }
    }

    public class LocalSettingsViewState
    {
        public LocalSettingsValues Current { get; set; }
        public LocalSettingsValues Defaults { get; set; }
        public IReadOnlyList<GraphicsPreset> GraphicsChoices { get; set; }
        public IReadOnlyList<PlaybackSpeedChoice> PlaybackSpeeds { get; set; }
        public bool CanSave { get; set; }
        public bool MusicGroupAvailable { get; set; }
        public bool EffectsGroupAvailable { get; set; }
        public bool MusicEnabled { get; set; } = true;
        public bool EffectsEnabled { get; set; } = true;
        public bool ShowWindowSizeOptions { get; set; }
        public DesktopWindowMode WindowMode { get; set; }
    }

    public class PlaybackSpeedChoice
    {
        public int Multiplier { get; set; }
        public bool IsAvailable { get; set; }
        public string LockReason { get; set; }
    }
}
