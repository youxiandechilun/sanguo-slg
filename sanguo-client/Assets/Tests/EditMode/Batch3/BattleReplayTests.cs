using System;
using System.Collections.Generic;
using Newtonsoft.Json;
using NUnit.Framework;
using Sanguo.BattlePlayer;
using Sanguo.Network;

namespace Sanguo.Tests.Batch3
{
    public sealed class BattleReplayTests
    {
        [Test]
        public void StatisticsCountActualLossAndHealingWithoutIncludingShieldsOrUnknownUnits()
        {
            var replay = JsonReplay(
                @"{""tick"":1,""type"":""hit"",""actor_id"":""a"",""target_id"":""d"",""damage"":9223372036854775807},
                  {""tick"":1,""type"":""skill"",""actor_id"":""a"",""target_id"":""d"",""damage"":9},
                  {""tick"":1,""type"":""shield"",""actor_id"":""d"",""target_id"":""d"",""damage"":500},
                  {""tick"":2,""type"":""tactic"",""actor_id"":""illusion"",""target_id"":""a"",""damage"":11},
                  {""tick"":2,""type"":""heal"",""actor_id"":""d"",""target_id"":""d"",""heal"":7}",
                2, @"{""unit_id"":""a"",""side"":0},{""unit_id"":""d"",""side"":1}");

            var rows = BattleReplayStatistics.Summarize(replay);
            Assert.That(rows.Count, Is.EqualTo(2));
            Assert.That(rows[0].DamageDealt, Is.EqualTo(9223372036854775816m));
            Assert.That(rows[0].DamageTaken, Is.EqualTo(11m));
            Assert.That(rows[1].DamageTaken, Is.EqualTo(rows[0].DamageDealt));
            Assert.That(rows[1].DamageDealt, Is.Zero);
            Assert.That(rows[1].Healing, Is.EqualTo(7m));
        }

        [Test]
        public void StatisticsUseTheEmptyStateForLegacyReportsWithoutCombatAmounts()
        {
            var replay = JsonReplay(@"{""tick"":1,""type"":""death"",""actor_id"":""a"",""target_id"":""d""}",
                1, @"{""unit_id"":""a"",""side"":0},{""unit_id"":""d"",""side"":1}");

            Assert.That(BattleReplayStatistics.Summarize(replay), Is.Empty);
        }

        [Test]
        public void AppliesTheLegacySceneHintWithoutRewritingEventsOrExplicitScenes()
        {
            var original = JsonReplay(@"{""tick"":1,""type"":""hit""}", 1);
            var contextual = original.WithSceneFallback("sheji");

            Assert.That(original.SceneType, Is.Null.Or.Empty);
            Assert.That(contextual.SceneType, Is.EqualTo("sheji"));
            Assert.That(contextual.Events, Is.SameAs(original.Events));
            Assert.That(contextual.WithSceneFallback("arena"), Is.SameAs(contextual));
        }

        [Test]
        public void InterpolatesPositionHpAndRageAtSixtyFramesPerSecond()
        {
            BattleReplay replay = JsonReplay(
                @"{""tick"":0,""type"":""charge"",""actor_id"":""a"",""remain_hp"":4000000020,""rage"":100},
                  {""tick"":1,""type"":""move"",""actor_id"":""a"",""remain_hp"":4000000020,""x"":240,""y"":150},
                  {""tick"":1,""type"":""hit"",""actor_id"":""d"",""target_id"":""a"",""remain_hp"":4000000000,""damage"":20},
                  {""tick"":1,""type"":""rage"",""actor_id"":""a"",""remain_hp"":4000000000,""rage"":200}",
                10);
            var controller = new BattleReplayController();
            controller.Load(replay, new[] { new BattleInitialUnit("a", 0, 0, 0) });
            controller.Play();
            for (int i = 0; i < 3; i++)
                controller.Tick(1d / 60);

            BattleUnitFrame frame = controller.GetUnitFrame(0);
            Assert.That(frame.Visible, Is.True);
            Assert.That(frame.Position.X, Is.EqualTo(.15).Within(1e-9));
            Assert.That(frame.Position.Y, Is.EqualTo(1d / 6).Within(1e-9));
            Assert.That(frame.Hp, Is.EqualTo(4000000010d));
            Assert.That(frame.Rage, Is.EqualTo(150d));
            for (int i = 0; i < 3; i++)
                controller.Tick(1d / 60);
            Assert.That(controller.GetUnitFrame(0).Position.X, Is.EqualTo(.2).Within(1e-9));
            Assert.That(controller.GetUnitFrame(0).Hp, Is.EqualTo(4000000000d));
            Assert.That(controller.GetUnitFrame(0).Rage, Is.EqualTo(200d));
        }

        [TestCase(BattlePlaybackSpeed.Normal)]
        [TestCase(BattlePlaybackSpeed.Double)]
        [TestCase(BattlePlaybackSpeed.Triple)]
        public void KeepsEventOrderAtAllPlaybackSpeeds(BattlePlaybackSpeed speed)
        {
            BattleReplay replay = JsonReplay(
                @"{""tick"":0,""type"":""charge"",""actor_id"":""a"",""remain_hp"":100},
                  {""tick"":0,""type"":""charge"",""actor_id"":""b"",""remain_hp"":100},
                  {""tick"":1,""type"":""move"",""actor_id"":""a"",""remain_hp"":100,""x"":240,""y"":150},
                  {""tick"":1,""type"":""cast"",""actor_id"":""a"",""target_id"":""b"",""remain_hp"":100},
                  {""tick"":1,""type"":""skill"",""actor_id"":""a"",""target_id"":""b"",""remain_hp"":80,""damage"":20},
                  {""tick"":1,""type"":""status"",""actor_id"":""a"",""target_id"":""b"",""remain_hp"":80},
                  {""tick"":2,""type"":""heal"",""actor_id"":""b"",""target_id"":""b"",""remain_hp"":90,""heal"":10},
                  {""tick"":2,""type"":""tactic"",""actor_id"":""a"",""target_id"":""b"",""remain_hp"":0,""damage"":90},
                  {""tick"":2,""type"":""death"",""actor_id"":""a"",""target_id"":""b"",""remain_hp"":0},
                  {""tick"":3,""type"":""future_event"",""actor_id"":""a"",""remain_hp"":100}", 3,
                @"{""unit_id"":""a"",""side"":0,""hp"":100,""rage"":25},
                  {""unit_id"":""b"",""side"":1,""hp"":0,""rage"":10}");
            var controller = new BattleReplayController();
            var listener = new RecordingListener();
            var played = new List<string>();
            controller.AddListener(listener);
            controller.EventPlayed += value => played.Add(value.Data.Type);
            controller.Load(replay);
            controller.SetSpeed(speed);
            controller.Play();

            for (int i = 0; i < 18 / (int)speed; i++)
                controller.Tick(1d / 60);

            Assert.That(controller.State, Is.EqualTo(BattlePlaybackState.Finished));
            Assert.That(played, Is.EqualTo(new[]
            {
                "charge", "charge", "move", "cast", "skill", "status", "heal", "tactic", "death", "future_event"
            }));
            Assert.That(listener.Events, Is.EqualTo(new[]
            {
                "spawn", "spawn", "move", "cast", "hit", "status", "heal", "terrain", "hit", "die", "end"
            }));
            Assert.That(controller.GetUnitFrame(0).Rage, Is.EqualTo(25));
            Assert.That(controller.GetUnitFrame(1).Visible, Is.False);
            Assert.That(controller.GetUnitFrame(1).Hp, Is.Zero);
        }

        [Test]
        public void PauseResumeSkipAndRestartUseAuthoritativeFinalUnits()
        {
            BattleReplay replay = JsonReplay(
                @"{""tick"":0,""type"":""charge"",""actor_id"":""a"",""remain_hp"":62},
                  {""tick"":6,""type"":""hit"",""actor_id"":""a"",""target_id"":""a"",""remain_hp"":35,""damage"":27}",
                6, @"{""unit_id"":""a"",""side"":0,""hp"":35,""rage"":41}");
            var controller = new BattleReplayController();
            var listener = new RecordingListener();
            controller.AddListener(listener);
            controller.Load(replay);
            controller.Play();
            controller.Tick(.2);
            controller.Pause();
            controller.Tick(1);
            Assert.That(controller.ElapsedSeconds, Is.EqualTo(.2).Within(1e-9));
            controller.Play();
            controller.SetSpeed(BattlePlaybackSpeed.Double);
            controller.Tick(.1);
            Assert.That(controller.ElapsedSeconds, Is.EqualTo(.4).Within(1e-9));
            Assert.That(controller.GetUnitFrame(0).HasPosition, Is.False);
            controller.Skip();
            controller.Skip();
            Assert.That(controller.ElapsedSeconds, Is.EqualTo(.6).Within(1e-9));
            Assert.That(listener.Events, Is.EqualTo(new[] { "spawn", "skip" }));
            Assert.That(controller.GetUnitFrame(0).Hp, Is.EqualTo(35));
            Assert.That(controller.GetUnitFrame(0).Rage, Is.EqualTo(41));
            controller.Restart();
            controller.Tick(.3);
            Assert.That(listener.Events, Is.EqualTo(new[] { "spawn", "skip", "spawn", "hit", "end" }));
        }

        [Test]
        public void NullListsAndOptionalMetadataAreSupported()
        {
            var replay = JsonConvert.DeserializeObject<BattleReplay>(
                @"{""tick_rate_hz"":10,""total_ticks"":0,""winner_side"":-1,""events"":null,""final_units"":null}",
                JsonProtocol.Settings);
            var controller = new BattleReplayController();
            int endings = 0;
            controller.BattleEnded += result =>
            {
                Assert.That(result.Replay.WinnerSide, Is.EqualTo(-1));
                endings++;
            };
            controller.Load(replay);
            controller.Play();
            Assert.That(replay.Events, Is.Empty);
            Assert.That(replay.FinalUnits, Is.Empty);
            Assert.That(endings, Is.EqualTo(1));
        }

        [Test]
        public void CallbacksObserveEachVersionOfSameTickUnitState()
        {
            BattleReplay replay = JsonReplay(
                @"{""tick"":0,""type"":""charge"",""actor_id"":""a"",""remain_hp"":100,""rage"":10},
                  {""tick"":0,""type"":""rage"",""actor_id"":""a"",""remain_hp"":100,""rage"":30},
                  {""tick"":0,""type"":""charge"",""actor_id"":""c"",""remain_hp"":100},
                  {""tick"":1,""type"":""cast"",""actor_id"":""b"",""target_id"":""a"",""remain_hp"":100},
                  {""tick"":1,""type"":""hit"",""actor_id"":""b"",""target_id"":""a"",""remain_hp"":0,""damage"":100},
                  {""tick"":1,""type"":""revive"",""actor_id"":""a"",""target_id"":""a"",""remain_hp"":40},
                  {""tick"":1,""type"":""heal"",""actor_id"":""a"",""target_id"":""a"",""remain_hp"":50,""heal"":10},
                  {""tick"":1,""type"":""move"",""actor_id"":""a"",""remain_hp"":50,""x"":240,""y"":150},
                  {""tick"":1,""type"":""move"",""actor_id"":""a"",""remain_hp"":50,""x"":360,""y"":150},
                  {""tick"":1,""type"":""hit"",""actor_id"":""b"",""target_id"":""c"",""remain_hp"":60,""damage"":40}", 2);
            var controller = new BattleReplayController();
            var frames = new List<BattleUnitFrame>();
            double otherUnitHpAtCast = 0;
            controller.Load(replay, new[] { new BattleInitialUnit("a", 0, 0, 0), new BattleInitialUnit("c", 0, 0, 1) });
            controller.EventPlayed += value =>
            {
                if (value.Data.ActorId != "c" && value.Data.TargetId != "c")
                    frames.Add(controller.GetUnitFrame(0));
                if (value.Data.Type == "cast")
                    otherUnitHpAtCast = controller.GetUnitFrame(1).Hp;
            };

            controller.Play();
            controller.Tick(.05);
            Assert.That(controller.GetUnitFrame(1).Hp, Is.EqualTo(80d));
            controller.Tick(.05);

            Assert.That(otherUnitHpAtCast, Is.EqualTo(100d));
            Assert.That(frames[0].Rage, Is.EqualTo(10d));
            Assert.That(frames[1].Rage, Is.EqualTo(30d));
            Assert.That(frames[2].Hp, Is.EqualTo(100d));
            Assert.That(frames[3].Hp, Is.Zero);
            Assert.That(frames[4].Hp, Is.EqualTo(40d));
            Assert.That(frames[5].Hp, Is.EqualTo(50d));
            Assert.That(frames[6].Position.X, Is.EqualTo(.2).Within(1e-9));
            Assert.That(frames[7].Position.X, Is.EqualTo(.3).Within(1e-9));
            Assert.That(controller.GetUnitFrame(0).Hp, Is.EqualTo(50d));
        }

        [Test]
        public void DefaultUltimatePublishesCastAndHitWhileExplicitUltimateCastsOnce()
        {
            BattleReplay replay = JsonReplay(
                @"{""tick"":1,""type"":""skill"",""actor_id"":""a"",""target_id"":""b"",""remain_hp"":90,
                    ""damage"":10,""skill_label"":""李典·无双绝技""},
                  {""tick"":2,""type"":""cast"",""actor_id"":""a"",""target_id"":""b"",""remain_hp"":90},
                  {""tick"":2,""type"":""skill"",""actor_id"":""a"",""target_id"":""b"",""remain_hp"":80,""damage"":10},
                  {""tick"":2,""type"":""skill"",""actor_id"":""a"",""target_id"":""b"",""remain_hp"":70,""damage"":10}", 3);
            var controller = new BattleReplayController();
            var listener = new RecordingListener();
            controller.AddListener(listener);
            controller.Load(replay);
            controller.Play();

            controller.Tick(.2);

            Assert.That(listener.Events, Is.EqualTo(new[] { "cast", "hit", "cast", "hit", "hit" }));
        }

        [TestCase("skip", BattlePlaybackState.Finished)]
        [TestCase("reset", BattlePlaybackState.Empty)]
        [TestCase("load", BattlePlaybackState.Playing)]
        public void ReentrantControlWaitsForCurrentEventToReachAllObservers(string operation,
            BattlePlaybackState expectedState)
        {
            BattleReplay replay = JsonReplay(
                @"{""tick"":1,""type"":""hit"",""actor_id"":""a"",""target_id"":""b"",""remain_hp"":15,""damage"":5},
                  {""tick"":2,""type"":""hit"",""actor_id"":""a"",""target_id"":""b"",""remain_hp"":10,""damage"":5}", 5);
            BattleReplay next = JsonReplay(
                @"{""tick"":0,""type"":""charge"",""actor_id"":""new"",""remain_hp"":100}", 4);
            var controller = new BattleReplayController();
            var observed = new List<string>();
            var first = new RecordingListener
            {
                Hit = _ =>
                {
                    switch (operation)
                    {
                        case "skip": controller.Skip(); break;
                        case "reset": controller.Reset(); break;
                        case "load": controller.Load(next); controller.Play(); break;
                    }
                }
            };
            var second = new RecordingListener { Hit = _ => observed.Add("hit") };
            controller.AddListener(first);
            controller.AddListener(second);
            controller.EventPlayed += value => observed.Add(value.Data.Type);
            controller.BattleEnded += _ => observed.Add("end");
            controller.Load(replay);
            controller.Play();

            controller.Tick(.3);

            Assert.That(controller.State, Is.EqualTo(expectedState));
            string[] expected = operation switch
            {
                "skip" => new[] { "hit", "hit", "end" },
                "load" => new[] { "hit", "hit", "charge" },
                _ => new[] { "hit", "hit" }
            };
            Assert.That(observed, Is.EqualTo(expected));
        }

        [Test]
        public void GridUsesMirroredColumnsAndRejectsInvalidSlots()
        {
            var mapper = new LandscapeGridMapper();
            for (int row = 0; row < LandscapeGridMapper.RowCount; row++)
            {
                for (int col = 0; col < LandscapeGridMapper.ColumnCount; col++)
                {
                    BattlePoint left = mapper.MapSlot(0, row, col);
                    BattlePoint right = mapper.MapSlot(1, row, col);
                    Assert.That(left.X, Is.LessThan(.5));
                    Assert.That(right.X, Is.GreaterThan(.5));
                    Assert.That(left.X + right.X, Is.EqualTo(1).Within(1e-9));
                    Assert.That(left.Y, Is.EqualTo(right.Y));
                }
            }
            Assert.Throws<ArgumentOutOfRangeException>(() => mapper.MapSlot(0, 3, 0));
            Assert.Throws<ArgumentOutOfRangeException>(() => mapper.MapSlot(1, 0, 4));
        }

        [Test]
        public void TickAndCallbackDispatchAllocateNoManagedMemory()
        {
            BattleReplay replay = JsonReplay(
                @"{""tick"":0,""type"":""charge"",""actor_id"":""a"",""remain_hp"":100},
                  {""tick"":1,""type"":""move"",""actor_id"":""a"",""remain_hp"":100,""x"":240,""y"":150},
                  {""tick"":1,""type"":""rage"",""actor_id"":""a"",""remain_hp"":100,""rage"":200}",
                1200);
            var controller = new BattleReplayController();
            var listener = new CountingListener();
            controller.AddListener(listener);
            controller.Load(replay, new[] { new BattleInitialUnit("a", 0, 0, 0) });
            controller.Play();
            for (int i = 0; i < 120; i++)
                controller.Tick(1d / 60);
            controller.Restart();

            long before = GC.GetAllocatedBytesForCurrentThread();
            for (int i = 0; i < 600; i++)
                controller.Tick(1d / 60);
            long after = GC.GetAllocatedBytesForCurrentThread();

            Assert.That(after - before, Is.Zero);
            Assert.That(listener.Moves, Is.EqualTo(2));
        }

        private static BattleReplay JsonReplay(string events, int totalTicks, string finalUnits = "") =>
            JsonConvert.DeserializeObject<BattleReplay>(
                "{\"seed\":9223372036854775807,\"tick_rate_hz\":10,\"winner_side\":0,\"total_ticks\":" +
                totalTicks + ",\"events\":[" + events + "],\"final_units\":[" + finalUnits + "]}",
                JsonProtocol.Settings);

        private sealed class RecordingListener : IBattleStageListener
        {
            public List<string> Events { get; } = new List<string>();
            public Action<BattleStageEvent> Hit { get; set; }
            public void OnUnitSpawn(in BattleStageEvent battleEvent) => Events.Add("spawn");
            public void OnUnitMove(in BattleStageEvent battleEvent) => Events.Add("move");
            public void OnHit(in BattleStageEvent battleEvent)
            {
                Events.Add("hit");
                Hit?.Invoke(battleEvent);
            }
            public void OnSkillCast(in BattleStageEvent battleEvent) => Events.Add("cast");
            public void OnStatusChange(in BattleStageEvent battleEvent) => Events.Add("status");
            public void OnHeal(in BattleStageEvent battleEvent) => Events.Add("heal");
            public void OnTerrainEffect(in BattleStageEvent battleEvent) => Events.Add("terrain");
            public void OnUnitDie(in BattleStageEvent battleEvent) => Events.Add("die");
            public void OnBattleEnd(in BattlePlaybackResult result) => Events.Add(result.Skipped ? "skip" : "end");
        }

        private sealed class CountingListener : IBattleStageListener
        {
            public int Moves { get; private set; }
            public void OnUnitSpawn(in BattleStageEvent battleEvent) { }
            public void OnUnitMove(in BattleStageEvent battleEvent) => Moves++;
            public void OnHit(in BattleStageEvent battleEvent) { }
            public void OnSkillCast(in BattleStageEvent battleEvent) { }
            public void OnStatusChange(in BattleStageEvent battleEvent) { }
            public void OnHeal(in BattleStageEvent battleEvent) { }
            public void OnTerrainEffect(in BattleStageEvent battleEvent) { }
            public void OnUnitDie(in BattleStageEvent battleEvent) { }
            public void OnBattleEnd(in BattlePlaybackResult result) { }
        }
    }
}
