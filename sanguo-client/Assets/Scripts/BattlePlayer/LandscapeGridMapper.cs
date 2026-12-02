using System;
using System.Collections.Generic;

namespace Sanguo.BattlePlayer
{
    public readonly struct BattlePoint
    {
        public BattlePoint(double x, double y)
        {
            X = x;
            Y = y;
        }

        public double X { get; }
        public double Y { get; }
    }

    public sealed class LandscapeGridMapper
    {
        public const int RowCount = 3;
        public const int ColumnCount = 4;

        private readonly double[] _attackerColumns;
        private readonly double[] _defenderColumns;
        private readonly double[] _rows;
        private readonly double _fieldWidth;
        private readonly double _fieldHeight;

        public LandscapeGridMapper() : this(1200, 900,
            new double[] { 120, 220, 320, 420 },
            new double[] { 1080, 980, 880, 780 },
            new double[] { 150, 450, 750 })
        {
        }

        public LandscapeGridMapper(double fieldWidth, double fieldHeight,
            IReadOnlyList<double> attackerColumns, IReadOnlyList<double> defenderColumns,
            IReadOnlyList<double> rows)
        {
            if (!ValidExtent(fieldWidth) || !ValidExtent(fieldHeight))
                throw new ArgumentOutOfRangeException(nameof(fieldWidth), "战场尺寸必须为有限正数。");

            _fieldWidth = fieldWidth;
            _fieldHeight = fieldHeight;
            _attackerColumns = CopyAxis(attackerColumns, ColumnCount, 0, fieldWidth / 2, true);
            _defenderColumns = CopyAxis(defenderColumns, ColumnCount, fieldWidth / 2, fieldWidth, false);
            _rows = CopyAxis(rows, RowCount, 0, fieldHeight, true);
        }

        public BattlePoint MapSlot(int side, int row, int column)
        {
            if ((uint)side > 1 || (uint)row >= RowCount || (uint)column >= ColumnCount)
                throw new ArgumentOutOfRangeException(nameof(row), "战斗双方各使用 4×3 阵位。");

            double x = side == 0 ? _attackerColumns[column] : _defenderColumns[column];
            return Normalize(x, _rows[row]);
        }

        public BattlePoint Normalize(double x, double y) =>
            new BattlePoint(ClampUnit(x / _fieldWidth), ClampUnit(y / _fieldHeight));

        private static double[] CopyAxis(IReadOnlyList<double> values, int count,
            double low, double high, bool ascending)
        {
            if (values == null || values.Count != count)
                throw new ArgumentException("阵位坐标数量不符合战场网格。", nameof(values));

            var copy = new double[count];
            for (int i = 0; i < count; i++)
            {
                double value = values[i];
                if (double.IsNaN(value) || value < low || value > high ||
                    (i > 0 && (ascending ? copy[i - 1] >= value : copy[i - 1] <= value)))
                    throw new ArgumentException("阵位坐标超出范围或顺序无效。", nameof(values));
                copy[i] = value;
            }
            return copy;
        }

        private static bool ValidExtent(double value) => value > 0 && !double.IsInfinity(value);
        private static double ClampUnit(double value) => Math.Max(0, Math.Min(1, value));
    }
}
