using System;
using System.IO;
using System.Threading.Tasks;
using NUnit.Framework;
using Sanguo.Config;
using Sanguo.Core;
using UnityEngine;

namespace Sanguo.Tests.Foundation
{
    public sealed class CoreConfigTests
    {
        [Test]
        public void AllSharedTablesLoadWithExpectedIndexesAndDigest()
        {
            var source = new DirectoryConfigSource(Path.Combine(Application.dataPath, "Configs"));
            var config = Task.Run(() => ConfigRepository.LoadAsync(source)).GetAwaiter().GetResult();
            Assert.That(config.Digests.Count, Is.EqualTo(35));
            Assert.That(config.BundleSha256.Length, Is.EqualTo(64));
            Assert.That(config.Generals.Count, Is.EqualTo(280));
            foreach (var general in config.Generals.Values)
            {
                Assert.That(general.EffectiveMaxHeroLevel(20), Is.EqualTo(20));
                Assert.That(general.EffectiveMaxHeroLevel(250), Is.EqualTo(200));
                Assert.That(general.CanUpgradeQuality, Is.False);
            }
            Assert.That(config.HeroQualities, Is.EquivalentTo(new[] { "white", "green", "blue", "purple", "red", "gold" }));
            Assert.That(config.Items.Count, Is.EqualTo(1532));
            Assert.That(config.Stratagems.Count, Is.EqualTo(20));
            Assert.That(config.GrowthModules.Count, Is.EqualTo(32));
            Assert.That(config.MainStages.Count, Is.EqualTo(400));
            Assert.That(config.EliteStages.Count, Is.EqualTo(40));
            for (int chapter = 1; chapter <= config.EliteStages.Count; chapter++)
            {
                var elite = config.EliteStages[chapter];
                Assert.That(elite.Chapter, Is.EqualTo(chapter));
                Assert.That(elite.UnlockStage, Is.EqualTo(chapter * 10));
            }
            Assert.That(config.Pve.DailyDungeons.Count, Is.EqualTo(9));
            Assert.That(config.Pve.DailyTiers, Is.EqualTo(12));
            Assert.That(config.Pve.TowerMaxFloors, Is.EqualTo(500));
            Assert.That(config.Pve.BaguaFloors, Is.EqualTo(15));
            Assert.That(config.ShejiCities.Count, Is.EqualTo(100));
            Assert.That(config.SandtableNodes.Count, Is.EqualTo(180));
            foreach (var node in config.SandtableNodes.Values)
            foreach (int neighbor in node.Neighbors)
                Assert.That(config.SandtableNodes[neighbor].Neighbors, Does.Contain(node.Id));

            var detached = config.GetTable("items");
            detached["version"] = "corrupted";
            var verified = Task.Run(() => ConfigRepository.LoadAsync(source, config.BundleSha256)).GetAwaiter().GetResult();
            Assert.That((string)verified.GetTable("items.json")["version"], Is.Not.EqualTo("corrupted"));
            Assert.Throws<InvalidDataException>(() =>
                Task.Run(() => ConfigRepository.LoadAsync(source, "corrupted")).GetAwaiter().GetResult());
        }

        [Test]
        public void ServerClockUsesMonotonicTimeAndShanghaiWeek()
        {
            long mono = 400;
            long sundayNight = DateTimeOffset.Parse("2026-12-06T15:59:58Z").ToUnixTimeMilliseconds();
            var clock = new ServerClock(() => sundayNight - 10000, () => mono);
            clock.Calibrate(sundayNight);
            Assert.That(clock.BusinessDay, Is.EqualTo(20261206));
            Assert.That(clock.UntilDailyReset().TotalMilliseconds, Is.EqualTo(2000));
            Assert.That(clock.UntilWeeklyReset().TotalMilliseconds, Is.EqualTo(2000));
            mono += 2500;
            clock.Calibrate(sundayNight - 100);
            Assert.That(clock.BusinessDay, Is.EqualTo(20261207));
            Assert.That(clock.UntilWeeklyReset().TotalSeconds, Is.EqualTo(604799.5));
        }

        [Test]
        public void ViewportAndNumberFormattingHandleWideScreensAndInt64Limits()
        {
            var viewport = SafeAreaViewport.Calculate(2520, 1080, new ViewportRect(65, 0, 2400, 1080));
            Assert.That(viewport.IsLandscape, Is.True);
            Assert.That(viewport.Viewport.X, Is.EqualTo(65));
            Assert.That(viewport.Aspect, Is.InRange(16f / 9, 21f / 9));
            Assert.That(viewport.ReferenceScale, Is.EqualTo(1));
            var format = new BigNumberFormatter();
            Assert.That(format.Format(12000), Is.EqualTo("1.2万"));
            Assert.That(format.Format(123000000), Is.EqualTo("1.23亿"));
            Assert.That(format.Format(long.MinValue), Is.EqualTo("-9223372.03万亿"));
            Assert.That(format.Format(long.MinValue), Is.SameAs(format.Format(long.MinValue)));
        }

        [Test]
        public void SessionRequestIdsAreDeterministicAndEnvironmentRequiresTlsInProduction()
        {
            var id = new RequestIdGenerator("test");
            Assert.That(id.Next(), Is.EqualTo("test-0000000000000001"));
            Assert.That(id.Next(), Is.EqualTo("test-0000000000000002"));
            Assert.That(GameEnvironment.Dev.WebSocketBase.Scheme, Is.EqualTo("ws"));
            Assert.That(GameEnvironment.Production("https://game.example.com").WebSocketBase.Scheme, Is.EqualTo("wss"));
            Assert.Throws<ArgumentException>(() => GameEnvironment.Production("http://game.example.com"));
        }
    }
}
