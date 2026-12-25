// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'teacher_homepage_controls_response.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TeacherHomepageControlsResponse _$TeacherHomepageControlsResponseFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'controls',
      'source',
      'teacher_id',
      'teacher_name',
      'teacher_short_code',
    ],
    requiredKeys: const [
      'controls',
      'teacher_id',
      'teacher_name',
      'teacher_short_code',
    ],
    disallowNullValues: const [
      'controls',
      'source',
      'teacher_id',
      'teacher_name',
      'teacher_short_code',
    ],
  );
  return TeacherHomepageControlsResponse(
    controls: TeacherHomepageControlsState.fromJson(
      json['controls'] as Map<String, dynamic>,
    ),
    source: json['source'] == null
        ? null
        : TeacherHomepageProfileView.fromJson(
            json['source'] as Map<String, dynamic>,
          ),
    teacherId: json['teacher_id'] as String,
    teacherName: json['teacher_name'] as String,
    teacherShortCode: json['teacher_short_code'] as String,
  );
}

Map<String, dynamic> _$TeacherHomepageControlsResponseToJson(
  TeacherHomepageControlsResponse instance,
) => <String, dynamic>{
  'controls': instance.controls.toJson(),
  'source': ?instance.source?.toJson(),
  'teacher_id': instance.teacherId,
  'teacher_name': instance.teacherName,
  'teacher_short_code': instance.teacherShortCode,
};
