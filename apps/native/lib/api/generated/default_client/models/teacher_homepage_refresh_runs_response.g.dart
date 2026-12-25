// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'teacher_homepage_refresh_runs_response.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TeacherHomepageRefreshRunsResponse _$TeacherHomepageRefreshRunsResponseFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'matched_count', 'unmatched_count'],
    requiredKeys: const ['items', 'matched_count', 'unmatched_count'],
    disallowNullValues: const ['items', 'matched_count', 'unmatched_count'],
  );
  return TeacherHomepageRefreshRunsResponse(
    items: (json['items'] as List<dynamic>)
        .map(
          (e) => TeacherHomepageRefreshRun.fromJson(e as Map<String, dynamic>),
        )
        .toList(),
    matchedCount: TeacherHomepageRefreshRunsResponse._read_matchedCount(
      json['matched_count'],
    ),
    unmatchedCount: TeacherHomepageRefreshRunsResponse._read_unmatchedCount(
      json['unmatched_count'],
    ),
  );
}

Map<String, dynamic> _$TeacherHomepageRefreshRunsResponseToJson(
  TeacherHomepageRefreshRunsResponse instance,
) => <String, dynamic>{
  'items': instance.items.map((e) => e.toJson()).toList(),
  'matched_count': ?TeacherHomepageRefreshRunsResponse._write_matchedCount(
    instance.matchedCount,
  ),
  'unmatched_count': ?TeacherHomepageRefreshRunsResponse._write_unmatchedCount(
    instance.unmatchedCount,
  ),
};
