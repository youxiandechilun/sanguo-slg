using System.Collections.Generic;
using Sanguo.App;
using Sanguo.UI.Generals.Archive;

namespace Sanguo.UI
{
    public sealed partial class MainCityHudController
    {
        private GeneralArchiveEntry _generalArchiveEntry;
        private GeneralArchivePanel _generalArchivePanel;
        private List<GeneralArchiveRow> _generalArchiveRows;
        private readonly HashSet<int> _generalArchiveOwned = new HashSet<int>();

        private void BindGeneralArchive(GameApp app)
        {
            if (_generalArchiveEntry != null) return;
            _generalArchiveEntry = GeneralArchiveEntry.Attach(_root);
            if (_generalArchiveEntry != null)
                _generalArchiveEntry.OpenRequested += () => OpenGeneralArchive(app);
        }

        private void OpenGeneralArchive(GameApp app)
        {
            if (!LoginSessionState.IsOnlineSession) return;
            if (_generalArchivePanel == null)
            {
                _generalArchivePanel = GeneralArchivePanel.TryMount(_root);
                if (_generalArchivePanel == null) return;
                _generalArchivePanel.CloseRequested += _generalArchivePanel.Hide;
            }
            if (_generalArchiveRows == null)
            {
                _generalArchiveRows = new List<GeneralArchiveRow>(app.Config.Generals.Count);
                foreach (var general in app.Config.Generals.Values)
                {
                    _generalArchiveRows.Add(new GeneralArchiveRow
                    {
                        Id = general.Id,
                        Name = general.Name,
                        Faction = general.Faction,
                        Troop = general.Troop,
                        QualityLabel = general.QualityLabel,
                        Aptitude = general.Aptitude,
                        MaxLevel = general.MaxLevel,
                        ObtainChannel = general.ObtainChannel
                    });
                }
            }

            _generalArchiveOwned.Clear();
            foreach (var general in app.Formation.Store.Snapshot.Owned)
                _generalArchiveOwned.Add(general.GeneralId);
            foreach (var row in _generalArchiveRows)
                row.IsOwned = _generalArchiveOwned.Contains(row.Id);
            _generalArchivePanel.Show(_generalArchiveRows);
        }

        private void DisposeGeneralArchive()
        {
            _generalArchiveEntry?.Dispose();
            _generalArchivePanel?.Dispose();
            _generalArchiveEntry = null;
            _generalArchivePanel = null;
            _generalArchiveRows = null;
            _generalArchiveOwned.Clear();
        }
    }
}
