using System;
using System.Threading.Tasks;
using NUnit.Framework;
using Sanguo.Arena;
using Sanguo.Core;
using Sanguo.Network;

namespace Sanguo.Tests.Batch3
{
    public sealed class ArenaProtocolTests
    {
        private const string Seat =
            @"{""server_id"":1001,""origin_server_id"":1001,""role_id"":9223372036854775707,
             ""rank"":51,""best_rank"":51,""revision"":""9223372036854775805""}";
        private const string Candidate =
            @"{""server_id"":1001,""origin_server_id"":1001,""role_id"":9223372036854775708,
             ""rank"":48,""best_rank"":48,""revision"":""9223372036854775806""}";
        private const string Replay = @"{""tick_rate_hz"":10,""total_ticks"":13}";

        [Test]
        public async Task ArenaCallsAllRoutesWithNumericSeatsAndTextChallengeIds()
        {
            var transport = new Batch3Transport();
            var clock = new ServerClock();
            var arena = new ArenaService(new GameHttpClient(GameEnvironment.Dev, clock, transport), clock);
            transport.Queue(@"{""remaining_attempts"":0,""candidates"":null}");
            transport.Queue("{\"seat\":" + Seat + ",\"remaining_attempts\":5}");
            transport.Queue("{\"seat\":" + Seat + ",\"candidates\":[" + Candidate + "],\"remaining_attempts\":5}");
            transport.Queue("{\"seat\":" + Seat + ",\"stale\":true,\"remaining_attempts\":5,\"replay\":" + Replay + "}");
            transport.Queue("{\"practice\":true,\"remaining_attempts\":0,\"replay\":" + Replay + "}");
            transport.Queue("{\"practice\":true,\"remaining_attempts\":0,\"replay\":" + Replay + "}");

            int replays = 0;
            arena.ReplayReady += replay => replays++;
            ArenaResult status = await arena.StatusAsync();
            Assert.That(status.Seat, Is.Null);
            Assert.That(status.Candidates, Is.Empty);
            await arena.EnterAsync("enter");
            ArenaResult refresh = await arena.RefreshAsync("refresh");
            ArenaSnapshot afterRefresh = arena.Store.Current;
            Assert.That(refresh.Seat.RoleId, Is.EqualTo(9223372036854775707L));
            Assert.That(refresh.Seat.Revision, Is.EqualTo(9223372036854775805L));
            Assert.That(refresh.Candidates[0].RoleId, Is.EqualTo(9223372036854775708L));
            ArenaResult challenge = await arena.ChallengeAsync("challenge", refresh.Candidates[0].RoleId);
            Assert.That(challenge.Stale, Is.True);
            Assert.That(challenge.Replay.TickRateHz, Is.EqualTo(10));
            ArenaResult practice = await arena.PracticeAsync("mirror");
            Assert.That(practice.Practice, Is.True);
            Assert.That(practice.RemainingAttempts, Is.Zero);
            Assert.That(arena.Store.Current.RemainingAttempts, Is.EqualTo(5));
            Assert.That(arena.Store.Current.Candidates, Is.SameAs(afterRefresh.Candidates));
            Assert.That(arena.Store.Current.LastBattle, Is.SameAs(practice));
            await arena.PracticeAsync("practice-target", refresh.Candidates[0].RoleId);
            Assert.That(replays, Is.EqualTo(3));

            transport.Check(0, "arena.status", "{}");
            transport.Check(1, "arena.enter", @"{""request_id"":""enter""}");
            transport.Check(2, "arena.refresh", @"{""request_id"":""refresh""}");
            transport.Check(3, "arena.challenge",
                @"{""request_id"":""challenge"",""target_role_id"":""9223372036854775708""}");
            transport.Check(4, "arena.practice", @"{""request_id"":""mirror""}");
            transport.Check(5, "arena.practice",
                @"{""request_id"":""practice-target"",""target_role_id"":""9223372036854775708""}");
        }

        [Test]
        public async Task RefreshCooldownUsesServerTimeAndResetClearsSeat()
        {
            const long serverNow = 1796180000000;
            long elapsed = 0;
            var transport = new Batch3Transport();
            var clock = new ServerClock(() => 1L, () => elapsed);
            var arena = new ArenaService(new GameHttpClient(GameEnvironment.Dev, clock, transport), clock);
            string deadline = DateTimeOffset.FromUnixTimeMilliseconds(serverNow).AddSeconds(10).ToString("O");
            transport.Queue("{\"seat\":" + Seat + ",\"remaining_attempts\":2,\"next_refresh_at\":\"" + deadline + "\"}");

            await arena.StatusAsync();
            Assert.That(arena.RefreshRemainingMilliseconds, Is.EqualTo(10000L));
            elapsed = 4250;
            Assert.That(arena.RefreshRemainingMilliseconds, Is.EqualTo(5750L));
            elapsed = 11000;
            Assert.That(arena.RefreshRemainingMilliseconds, Is.Zero);
            arena.Reset();
            Assert.That(arena.Store.Current.Seat, Is.Null);
            Assert.That(arena.Store.Current.RemainingAttempts, Is.Zero);
        }
    }
}
