using System;
using System.Collections.Generic;
using Sanguo.Domains.Shared;

namespace Sanguo.Pve
{
    public static class PveCommands
    {
        public static PveOperation<IReadOnlyList<CampaignStage>> CampaignList(int? stage = null) =>
            CampaignStages("list", stage);

        public static PveOperation<IReadOnlyList<CampaignStage>> CampaignStatus(int? stage = null) =>
            CampaignStages("status", stage);

        public static PveOperation<CampaignAttempt> CampaignStart(string requestId, int stage) =>
            CampaignAttempt("start", WriteId(requestId), stage);

        public static PveOperation<CampaignAttempt> CampaignResume(string reference = null) =>
            CampaignAttempt("resume", reference: reference);

        public static PveOperation<CampaignAttempt> CampaignIgnite(string requestId, int stage, string reference) =>
            CampaignAttempt("ignite", WriteId(requestId), stage, reference);

        public static PveOperation<CampaignAttempt> CampaignAbandon(string requestId, int stage, string reference) =>
            CampaignAttempt("abandon", WriteId(requestId), stage, reference);

        public static PveOperation<CampaignBattle> CampaignTrial(string requestId) =>
            CampaignBattle("trial", requestId);

        public static PveOperation<CampaignBattle> CampaignTrialSkip(string requestId) =>
            CampaignBattle("trial_skip", requestId);

        public static PveOperation<CampaignBattle> CampaignFight(string requestId, int stage,
            bool? ignite = null, string reference = null) =>
            CampaignBattle("fight", requestId, stage, reference: reference, choice: ignite == true ? 1 : null);

        public static PveOperation<CampaignBattle> CampaignSweep(string requestId, int stage, int? count = null) =>
            CampaignBattle("sweep", requestId, stage, SweepCount(count));

        public static PveOperation<AfkStatus> AfkStatus() =>
            new PveOperation<AfkStatus>(PveMode.Afk, new PveRequest("afk", "status"),
                (store, value) => store.Afk = value);

        public static PveOperation<AfkClaim> AfkClaim(string requestId) => ClaimAfk("claim", requestId);

        public static PveOperation<AfkClaim> AfkQuick(string requestId) => ClaimAfk("quick", requestId);

        public static PveOperation<IReadOnlyList<EliteBoss>> EliteList(int? generalId = null) =>
            new PveOperation<IReadOnlyList<EliteBoss>>(PveMode.Elite,
                new PveRequest("elite", "list", generalId: generalId),
                (store, values) => store.SetElite(values, generalId.GetValueOrDefault() == 0),
                DomainCollections.FreezeList);

        public static PveOperation<EliteBoss> EliteChallenge(string requestId, int stage) =>
            UpdateElite("challenge", requestId, stage);

        public static PveOperation<EliteBoss> EliteSweep(string requestId, int stage, int? count = null) =>
            UpdateElite("sweep", requestId, stage, SweepCount(count));

        public static PveOperation<EliteBoss> EliteReset(string requestId, int stage) =>
            UpdateElite("reset", requestId, stage);

        public static PveOperation<IReadOnlyList<DailyDungeon>> DailyList(string dungeon = null) =>
            UpdateDailies("list", key: dungeon, replace: string.IsNullOrEmpty(dungeon));

        public static PveOperation<DailyChallengeData> DailyChallenge(string requestId, string dungeon, int difficulty) =>
            new PveOperation<DailyChallengeData>(PveMode.Daily,
                new PveRequest("daily", "challenge", WriteId(requestId), key: dungeon, difficulty: difficulty),
                (store, value) => store.SetDaily(value.Dungeons, false, value.Won ? difficulty : null),
                DailyChallengeData.Require);

        public static PveOperation<IReadOnlyList<DailyDungeon>> DailySweep(string requestId, string dungeon,
            int difficulty, int? count = null) =>
            UpdateDailies("sweep", WriteId(requestId), dungeon, difficulty, SweepCount(count));

        public static PveOperation<DailyDungeon> DailyBuy(string requestId, string dungeon, int? count = null) =>
            new PveOperation<DailyDungeon>(PveMode.Daily,
                new PveRequest("daily", "buy", WriteId(requestId), key: dungeon, count: SweepCount(count)),
                (store, value) => store.SetDaily(new[] { value }, false));

        public static PveOperation<IReadOnlyList<DailyDungeon>> DailySweepAll(string requestId) =>
            UpdateDailies("sweep_all", WriteId(requestId));

        public static PveOperation<TowerStatus> TowerStatus(int? stage = null) =>
            UpdateTower("status", stage: stage);

        public static PveOperation<TowerStatus> TowerChallenge(string requestId, int stage) =>
            UpdateTower("challenge", WriteId(requestId), stage);

        public static PveOperation<TowerStatus> TowerSweep(string requestId) =>
            UpdateTower("sweep", WriteId(requestId));

        public static PveOperation<DemonStatus> DemonStatus() => UpdateDemon("status");

        public static PveOperation<IReadOnlyList<DemonRank>> DemonRank(int? count = null) =>
            new PveOperation<IReadOnlyList<DemonRank>>(PveMode.DemonBoss,
                new PveRequest("demon_boss", "rank", count: count == 30 ? null : count),
                (store, values) => store.DemonLeaderboard = values,
                DomainCollections.FreezeList);

        public static PveOperation<DemonStatus> DemonBuy(string requestId) =>
            UpdateDemon("buy", WriteId(requestId));

        public static PveOperation<DemonStatus> DemonChallenge(string requestId) =>
            UpdateDemon("challenge", WriteId(requestId));

        public static PveOperation<DemonStatus> DemonClaim(string requestId, int milestoneTier) =>
            UpdateDemon("claim", WriteId(requestId), milestoneTier);

        public static PveOperation<MazeStatus> BaguaStatus() => UpdateMaze("status");

        public static PveOperation<MazeStatus> BaguaChoose(string requestId, int? choice = null,
            int? stage = null, IReadOnlyList<int> generalIds = null, int? generalId = null) =>
            UpdateMaze("choose", WriteId(requestId), stage: stage, choice: choice,
                generalIds: generalIds, generalId: generalId);

        public static PveOperation<MazeStatus> BaguaChallenge(string requestId, int? choice = null,
            int? stage = null, IReadOnlyList<int> generalIds = null) =>
            UpdateMaze("challenge", WriteId(requestId), stage: stage, choice: choice, generalIds: generalIds);

        public static PveOperation<MazeStatus> BaguaRelic(string requestId, int choice, int? stage = null) =>
            UpdateMaze("relic", WriteId(requestId), stage: stage, choice: choice);

        public static PveOperation<MazeStatus> BaguaRevive(string requestId, bool paid = false) =>
            UpdateMaze("revive", WriteId(requestId), key: paid ? "paid" : null);

        public static PveOperation<MazeStatus> BaguaBuy(string requestId, string offerId) =>
            UpdateMaze("buy", WriteId(requestId), key: offerId);

        public static PveOperation<MazeStatus> BaguaSkip(string requestId) =>
            UpdateMaze("skip", WriteId(requestId));

        private static PveOperation<IReadOnlyList<CampaignStage>> CampaignStages(string action, int? stage) =>
            new PveOperation<IReadOnlyList<CampaignStage>>(PveMode.Campaign,
                new PveRequest("campaign", action, stage: stage),
                (store, values) => store.SetCampaign(values, stage.GetValueOrDefault() == 0),
                DomainCollections.FreezeList);

        private static PveOperation<CampaignAttempt> CampaignAttempt(string action, string requestId = null,
            int? stage = null, string reference = null) =>
            new PveOperation<CampaignAttempt>(PveMode.Campaign,
                new PveRequest("campaign", action, requestId, reference: reference, stage: stage),
                (store, value) => store.ActiveCampaignAttempt = value.Active ? value : null);

        private static PveOperation<CampaignBattle> CampaignBattle(string action, string requestId,
            int? stage = null, int? count = null, string reference = null, int? choice = null) =>
            new PveOperation<CampaignBattle>(PveMode.Campaign,
                new PveRequest("campaign", action, WriteId(requestId), reference: reference, stage: stage,
                    count: count, choice: choice),
                (store, value) => store.SetCampaignBattle(value, action == "fight"));

        private static PveOperation<AfkClaim> ClaimAfk(string action, string requestId) =>
            new PveOperation<AfkClaim>(PveMode.Afk,
                new PveRequest("afk", action, WriteId(requestId)),
                (store, value) => store.LatestAfkClaim = value);

        private static PveOperation<EliteBoss> UpdateElite(string action, string requestId, int stage, int? count = null) =>
            new PveOperation<EliteBoss>(PveMode.Elite,
                new PveRequest("elite", action, WriteId(requestId), stage: stage, count: count),
                (store, value) => store.SetElite(new[] { value }, false));

        private static PveOperation<IReadOnlyList<DailyDungeon>> UpdateDailies(string action,
            string requestId = null, string key = null, int? difficulty = null, int? count = null,
            bool replace = false) =>
            new PveOperation<IReadOnlyList<DailyDungeon>>(PveMode.Daily,
                new PveRequest("daily", action, requestId, key: key, difficulty: difficulty, count: count),
                (store, values) => store.SetDaily(values, replace),
                DomainCollections.FreezeList);

        private static PveOperation<TowerStatus> UpdateTower(string action, string requestId = null, int? stage = null) =>
            new PveOperation<TowerStatus>(PveMode.Tower,
                new PveRequest("tower", action, requestId, stage: stage),
                (store, value) => store.SetTower(value, stage.GetValueOrDefault() > 0 && action == "status"));

        private static PveOperation<DemonStatus> UpdateDemon(string action, string requestId = null, int? stage = null) =>
            new PveOperation<DemonStatus>(PveMode.DemonBoss,
                new PveRequest("demon_boss", action, requestId, stage: stage),
                (store, value) => store.SetDemon(value));

        private static PveOperation<MazeStatus> UpdateMaze(string action, string requestId = null, string key = null,
            int? stage = null, int? choice = null, IReadOnlyList<int> generalIds = null, int? generalId = null) =>
            new PveOperation<MazeStatus>(PveMode.BaguaMaze,
                new PveRequest("bagua_maze", action, requestId, key: key, stage: stage, choice: choice,
                    generalId: generalId, generalIds: generalIds),
                (store, value) => store.Maze = value);

        private static int? SweepCount(int? count) => count == 1 ? null : count;

        private static string WriteId(string value)
        {
            if (value == null)
                throw new ArgumentNullException(nameof(value), "副本写操作需要请求号。");
            return value;
        }
    }
}
