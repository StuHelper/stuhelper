import '../../core/ui.dart';

Widget violations(
  BuildContext c,
  ViolationCategory? value,
  ValueChanged<ViolationCategory> change,
) => Choice(c.tr('quick.category'), value, {
  for (final code in ViolationCategory.values)
    code: c.tr('violation.categories.${code.value}.name'),
}, change);

Widget report(
  BuildContext c,
  Future<void> Function(String category, String reason) submit, {
  ViolationCategory? initialCategory,
  String label = 'academic.review.report',
}) => Run(c.tr(label), () async {
  ViolationCategory? code = initialCategory;
  var reason = '';
  await panel(
    c,
    c.tr(label),
    StatefulBuilder(
      builder: (context, set) => StackList([
        violations(context, code, (v) => set(() => code = v)),
        Input(
          context.tr('academic.review.reason'),
          (v) => set(() => reason = v),
          multiline: true,
        ),
        Run(
          context.tr('common.submit'),
          code == null || reason.trim().isEmpty
              ? null
              : () async {
                  await submit(code!.value, reason.trim());
                  if (context.mounted) context.pop();
                },
          filled: true,
        ),
      ]),
    ),
  );
});
