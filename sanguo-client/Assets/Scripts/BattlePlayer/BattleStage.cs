namespace Sanguo.BattlePlayer
{
    public enum BattlePlaybackState
    {
        Empty,
        Ready,
        Playing,
        Paused,
        Finished
    }

    public enum BattlePlaybackSpeed
    {
        Normal = 1,
        Double = 2,
        Triple = 3
    }

    public readonly struct BattleInitialUnit
    {
        public BattleInitialUnit(string unitId, int side, int row, int column)
        {
            UnitId = unitId;
            Side = side;
            Row = row;
            Column = column;
        }

        public string UnitId { get; }
        public int Side { get; }
        public int Row { get; }
        public int Column { get; }
    }

    public readonly struct BattleUnitFrame
    {
        internal BattleUnitFrame(string unitId, int side, bool visible, BattlePoint position,
            bool hasPosition, double hp, bool hasHp, double rage, bool hasRage)
        {
            UnitId = unitId;
            Side = side;
            Visible = visible;
            Position = position;
            HasPosition = hasPosition;
            Hp = hp;
            HasHp = hasHp;
            Rage = rage;
            HasRage = hasRage;
        }

        public string UnitId { get; }
        public int Side { get; }
        public bool Visible { get; }
        public BattlePoint Position { get; }
        public bool HasPosition { get; }
        public double Hp { get; }
        public bool HasHp { get; }
        public double Rage { get; }
        public bool HasRage { get; }
    }

    public readonly struct BattleStageEvent
    {
        internal BattleStageEvent(ReplayEvent data, int actorIndex, int targetIndex)
        {
            Data = data;
            ActorIndex = actorIndex;
            TargetIndex = targetIndex;
        }

        public ReplayEvent Data { get; }
        public int ActorIndex { get; }
        public int TargetIndex { get; }
    }

    public readonly struct BattlePlaybackResult
    {
        internal BattlePlaybackResult(BattleReplay replay, bool skipped)
        {
            Replay = replay;
            Skipped = skipped;
        }

        public BattleReplay Replay { get; }
        public bool Skipped { get; }
    }

    public interface IBattleStageListener
    {
        void OnUnitSpawn(in BattleStageEvent battleEvent);
        void OnUnitMove(in BattleStageEvent battleEvent);
        void OnHit(in BattleStageEvent battleEvent);
        void OnSkillCast(in BattleStageEvent battleEvent);
        void OnStatusChange(in BattleStageEvent battleEvent);
        void OnHeal(in BattleStageEvent battleEvent);
        void OnTerrainEffect(in BattleStageEvent battleEvent);
        void OnUnitDie(in BattleStageEvent battleEvent);
        void OnBattleEnd(in BattlePlaybackResult result);
    }
}
