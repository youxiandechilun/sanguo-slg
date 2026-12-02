using System;
using System.Collections.Generic;
using System.Collections.ObjectModel;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.BattlePlayer;
using Sanguo.Domains.Shared;
using Sanguo.Network;

namespace Sanguo.Domains.Preview
{
    public sealed class GamePreviewService
    {
        private static readonly IReadOnlyDictionary<int, PreviewGeneral> EmptyGenerals =
            new ReadOnlyDictionary<int, PreviewGeneral>(new Dictionary<int, PreviewGeneral>());
        private readonly GameHttpClient _http;
        private readonly RoleOperationGate _savedOperations;

        public GamePreviewService(GameHttpClient http)
        {
            _http = http ?? throw new ArgumentNullException(nameof(http));
            _savedOperations = new RoleOperationGate(http);
        }

        public async Task<IReadOnlyDictionary<int, PreviewGeneral>> GetGeneralsAsync(
            CancellationToken cancellationToken = default)
        {
            var roster = await _http.PostAsync<Dictionary<int, PreviewGeneral>>(
                "config.generals", null, cancellationToken);
            return roster == null || roster.Count == 0
                ? EmptyGenerals
                : new ReadOnlyDictionary<int, PreviewGeneral>(roster);
        }

        public Task<ShejiCitiesConfig> GetShejiCitiesAsync(CancellationToken cancellationToken = default) =>
            _http.PostAsync<ShejiCitiesConfig>("sheji.cities", null, cancellationToken);

        public Task<BattleReplay> SimulateAsync(BattlePreviewRequest request,
            CancellationToken cancellationToken = default)
        {
            if (request == null)
                throw new ArgumentNullException(nameof(request));
            return _http.PostAsync<BattleReplay>("battle.simulate", request, cancellationToken);
        }

        public Task<BattleReplay> SimulateSavedAsync(long defenderPlayerId, long? seed = null,
            string sceneType = null, CancellationToken cancellationToken = default)
        {
            var request = new SavedBattlePreviewRequest(defenderPlayerId, seed, sceneType);
            return _savedOperations.RunAsync(async scope =>
            {
                BattleReplay replay = await scope.PostAsync<BattleReplay>("battle.simulate", request);
                scope.Check();
                return replay;
            }, cancellationToken);
        }
    }
}
