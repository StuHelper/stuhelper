import '../../core/session_controller.dart';
import '../../core/validators.dart';

typedef CampusVisit = ({String school, String kind, String code, String title});
final _visits = Expando<List<CampusVisit>>();

// Never persist page titles. The existing server course history is separate
// from this foreground list of successful canonical course and teacher reads.
void recordCampusVisit(
  SessionController session, {
  required String school,
  required String kind,
  required String code,
  required String title,
}) {
  if (!session.foreground.value ||
      !session.member ||
      !session.capabilities.contains('catalog') ||
      school.isEmpty ||
      title.isEmpty ||
      (kind != 'teacher' && kind != 'course') ||
      !shortCodePattern.hasMatch(code)) {
    return;
  }
  var rows = _visits[session];
  if (rows == null) {
    rows = _visits[session] = <CampusVisit>[];
    session.sensitive.addListener(rows.clear);
  }
  rows.removeWhere(
    (row) => row.kind == kind && row.code == code && row.school == school,
  );
  rows.insert(0, (school: school, kind: kind, code: code, title: title));
  if (rows.length > 6) rows.removeLast();
}

void clearCampusCourseVisits(SessionController session) {
  _visits[session]?.removeWhere((visit) => visit.kind == 'course');
}

List<CampusVisit> campusVisits(SessionController session, String school) {
  if (!session.foreground.value ||
      !session.member ||
      !session.capabilities.contains('catalog')) {
    return const [];
  }
  return _visits[session]?.where((row) => row.school == school).toList() ??
      const [];
}
