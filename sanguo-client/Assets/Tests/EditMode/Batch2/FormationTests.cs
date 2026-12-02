using System.Threading.Tasks;
using NUnit.Framework;
using Sanguo.Domains.Formation;

namespace Sanguo.Tests.Batch2
{
    public sealed class FormationTests
    {
        private const long FirstGeneralId = 701234567890123461;
        private const long DraftVersion = 701234567890123462;
        private const long SnapshotId = 701234567890123463;

        [Test]
        public async Task SavePublishAndReadUseIndependentDraftAndDefenseVersions()
        {
            var transport = new ScriptedTransport();
            var service = new FormationService(transport.CreateClient());
            transport.Expect("formation.list", "{}",
                "[{\"mode\":\"arena\",\"version\":0,\"draft\":{\"squads\":null}},{\"mode\":\"pve\",\"version\":3,\"draft\":{\"squads\":[{\"slots\":[{\"row\":1,\"col\":3,\"general_instance_id\":701234567890123461}]}]}}]");
            transport.Expect("formation.owned", "{}",
                "[{\"general_instance_id\":701234567890123461,\"general_id\":3401,\"stars\":4}]");
            transport.Expect("formation.save",
                "{\"request_id\":\"save\",\"mode\":\"arena\",\"version\":0,\"draft\":{\"squads\":[{\"slots\":[{\"row\":0,\"col\":0,\"general_instance_id\":701234567890123461}],\"commander_instance_id\":701234567890123461}]}}",
                "{\"version\":701234567890123462}");
            transport.Expect("formation.defense.publish", "{\"request_id\":\"publish\",\"version\":701234567890123462}",
                "{\"version\":701234567890123463}");
            transport.Expect("formation.defense.get", "{}",
                "{\"snapshot_id\":701234567890123463,\"preset_version\":701234567890123462,\"mode\":\"arena\",\"squad_power\":[9007199254740993]," +
                "\"squads\":[{\"units\":[{\"unit_id\":\"g701234567890123461\",\"general_id\":3401,\"stats\":[50,1.5],\"carry\":{\"hp\":50000,\"rage\":9.5}}]," +
                "\"conditional\":{\"g701234567890123461\":{\"first_hit\":1.2}}}]}");

            var refreshed = await service.RefreshAsync();
            Assert.That(refreshed.Presets.Count, Is.EqualTo(5));
            Assert.That(refreshed.PresetFor(FormationMode.Arena).Draft.Squads, Is.Empty);
            Assert.That(refreshed.PresetFor(FormationMode.Pve).Draft.Squads[0].Slots[0].GeneralInstanceId, Is.EqualTo(FirstGeneralId));

            var owned = await service.RefreshOwnedAsync();
            Assert.That(owned[0].GeneralInstanceId, Is.EqualTo(FirstGeneralId));

            var slot = new FormationSlot(0, 0, FirstGeneralId);
            var draft = new FormationDraft(new[] { new FormationSquad(new[] { slot }, commanderInstanceId: FirstGeneralId) });
            var version = await service.SaveAsync(FormationMode.Arena, 0, draft, "save");
            var published = await service.PublishDefenseAsync(version, "publish");
            var defense = await service.RefreshDefenseAsync();

            Assert.That(version, Is.EqualTo(DraftVersion));
            Assert.That(published, Is.EqualTo(SnapshotId));
            Assert.That(service.Store.Snapshot.PresetFor(FormationMode.Arena).Version, Is.EqualTo(DraftVersion));
            Assert.That(service.Store.Snapshot.PresetFor(FormationMode.Pve).Version, Is.EqualTo(3L));
            Assert.That(service.Store.Snapshot.PublishedSnapshotId, Is.EqualTo(SnapshotId));
            Assert.That(defense.SquadPower[0], Is.EqualTo(9007199254740993L));
            Assert.That(defense.Squads[0].Units[0].Carry.Hp, Is.EqualTo(50000L));
            Assert.That(defense.Squads[0].Conditional["g701234567890123461"]["first_hit"], Is.EqualTo(1.2));
            transport.VerifyComplete();
        }

        [Test]
        public void ValidatorRejectsOutOfBoundsCellsAndDuplicateInstancesAcrossSandtableSquads()
        {
            var transport = new ScriptedTransport();
            var service = new FormationService(transport.CreateClient(), new[] { 1, 2 });
            var valid = new FormationSquad(new[] { new FormationSlot(2, 3, 8, 9) });
            var sameGeneral = new FormationSquad(new[] { new FormationSlot(0, 0, 8) });
            var sameStratagem = new FormationSquad(new[] { new FormationSlot(0, 0, 10, 9) });
            var invalidCell = new FormationSquad(new[] { new FormationSlot(3, 0, 11) });
            var invalidCommander = new FormationSquad(new[] { new FormationSlot(0, 3, 1) }, commanderInstanceId: 2);
            var invalidFormation = new FormationSquad(new[] { new FormationSlot(0, 3, 1) }, formationId: 3);

            Assert.That(service.Validate(FormationMode.Pve, new FormationDraft(null)), Is.EqualTo(FormationValidation.Valid));
            Assert.That(service.Validate(FormationMode.Pve, new FormationDraft(new[] { valid, sameGeneral })), Is.EqualTo(FormationValidation.TooManySquads));
            Assert.That(service.Validate(FormationMode.Sandtable, new FormationDraft(new[] { valid, sameGeneral })), Is.EqualTo(FormationValidation.DuplicateGeneral));
            Assert.That(service.Validate(FormationMode.Sandtable, new FormationDraft(new[] { valid, sameStratagem })), Is.EqualTo(FormationValidation.DuplicateStratagem));
            Assert.That(service.Validate(FormationMode.Pve, new FormationDraft(new[] { invalidCell })), Is.EqualTo(FormationValidation.InvalidCell));
            Assert.That(service.Validate(FormationMode.Pve, new FormationDraft(new[] { invalidCommander })), Is.EqualTo(FormationValidation.CommanderNotDeployed));
            Assert.That(service.Validate(FormationMode.Pve, new FormationDraft(new[] { invalidFormation })), Is.EqualTo(FormationValidation.InvalidSquad));
            transport.VerifyComplete();
        }
    }
}
