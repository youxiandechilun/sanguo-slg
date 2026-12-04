namespace Sanguo.UI
{
    public readonly struct HeroUpgradeIntent
    {
        public HeroUpgradeIntent(int moduleId, int generalId, int steps = 1, string key = null, string slot = null)
        {
            ModuleId = moduleId;
            GeneralId = generalId;
            Steps = steps;
            Key = key;
            Slot = slot;
        }

        public int ModuleId { get; }
        public int GeneralId { get; }
        public int Steps { get; }
        public string Key { get; }
        public string Slot { get; }
    }
}
