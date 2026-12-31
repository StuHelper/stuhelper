import 'package:material_ui/material_ui.dart';

/// Small timetable and comparison grids have variable row heights. Keep
/// each label in the same row as its cells, and scroll only the value columns.
class ShPinnedGrid extends StatefulWidget {
  const ShPinnedGrid({
    super.key,
    required this.rows,
    required this.axisWidth,
    required this.cellWidth,
  });
  final List<List<Widget>> rows;
  final double axisWidth;
  final double cellWidth;

  @override
  State<ShPinnedGrid> createState() => _ShPinnedGridState();
}

class _ShPinnedGridState extends State<ShPinnedGrid> {
  final controllers = <ScrollController>[];
  bool syncing = false;

  void sync(ScrollController source) {
    if (syncing || !source.hasClients) return;
    syncing = true;
    try {
      for (final row in controllers) {
        if (row == source ||
            !row.hasClients ||
            !row.position.hasContentDimensions) {
          continue;
        }
        final x = source.offset.clamp(0.0, row.position.maxScrollExtent);
        if (row.offset != x) row.jumpTo(x);
      }
    } finally {
      syncing = false;
    }
  }

  @override
  void didUpdateWidget(ShPinnedGrid oldWidget) {
    super.didUpdateWidget(oldWidget);
    resize();
  }

  @override
  void initState() {
    super.initState();
    resize();
  }

  void resize() {
    while (controllers.length > widget.rows.length) {
      controllers.removeLast().dispose();
    }
    while (controllers.length < widget.rows.length) {
      final controller = ScrollController(
        keepScrollOffset: false,
        initialScrollOffset: controllers.firstOrNull?.hasClients == true
            ? controllers.first.offset
            : 0,
      );
      controller.addListener(() => sync(controller));
      controllers.add(controller);
    }
  }

  @override
  void dispose() {
    for (final controller in controllers) {
      controller.dispose();
    }
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => LayoutBuilder(
    builder: (c, bounds) {
      final axis = widget.axisWidth.clamp(0.0, bounds.maxWidth * .38);
      final count = widget.rows.first.length - 1;
      final content = (widget.cellWidth * count).clamp(
        bounds.maxWidth - axis,
        double.infinity,
      );
      Widget row(int index, List<Widget> cells) => SingleChildScrollView(
        controller: controllers[index],
        scrollDirection: Axis.horizontal,
        physics: const ClampingScrollPhysics(),
        child: SizedBox(
          width: content,
          child: Table(
            defaultVerticalAlignment: TableCellVerticalAlignment.middle,
            children: [TableRow(children: cells.sublist(1))],
          ),
        ),
      );
      return Table(
        columnWidths: {0: FixedColumnWidth(axis)},
        border: TableBorder(
          horizontalInside: BorderSide(color: Theme.of(c).dividerColor),
        ),
        children: [
          for (final (i, cells) in widget.rows.indexed)
            TableRow(
              children: [
                cells.first,
                if (i == 0 && content > bounds.maxWidth - axis)
                  Scrollbar(
                    thumbVisibility: true,
                    controller: controllers.first,
                    child: Padding(
                      padding: const EdgeInsets.only(bottom: 8),
                      child: row(i, cells),
                    ),
                  )
                else
                  row(i, cells),
              ],
            ),
        ],
      );
    },
  );
}
