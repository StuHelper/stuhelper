// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'resource.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Resource _$ResourceFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'access',
      'campus',
      'course_id',
      'course_name',
      'directory_id',
      'entitlement',
      'history',
      'id',
      'mine',
      'revision',
      'school',
      'short_code',
      'state',
      'teacher_id',
      'term_id',
      'uploader',
      'version',
    ],
    requiredKeys: const [
      'access',
      'campus',
      'course_id',
      'course_name',
      'id',
      'mine',
      'revision',
      'school',
      'short_code',
      'state',
      'uploader',
      'version',
    ],
    disallowNullValues: const [
      'access',
      'campus',
      'course_id',
      'course_name',
      'directory_id',
      'entitlement',
      'id',
      'mine',
      'revision',
      'school',
      'short_code',
      'state',
      'teacher_id',
      'term_id',
      'version',
    ],
  );
  return Resource(
    access: Resource._read_access(json['access']),
    campus: json['campus'] as String,
    courseId: json['course_id'] as String,
    courseName: json['course_name'] as String,
    directoryId: json['directory_id'] as String?,
    entitlement: json['entitlement'] == null
        ? null
        : EntitlementStatus.fromJson(
            json['entitlement'] as Map<String, dynamic>,
          ),
    history: (json['history'] as List<dynamic>?)
        ?.map((e) => Version.fromJson(e as Map<String, dynamic>))
        .toList(),
    id: json['id'] as String,
    mine: json['mine'] as bool,
    revision: Resource._read_revision(json['revision']),
    school: json['school'] as String,
    shortCode: json['short_code'] as String,
    state: json['state'] as String,
    teacherId: json['teacher_id'] as String?,
    termId: json['term_id'] as String?,
    uploader: json['uploader'] as String?,
    version: Version.fromJson(json['version'] as Map<String, dynamic>),
  );
}

Map<String, dynamic> _$ResourceToJson(Resource instance) => <String, dynamic>{
  'access': ?Resource._write_access(instance.access),
  'campus': instance.campus,
  'course_id': instance.courseId,
  'course_name': instance.courseName,
  'directory_id': ?instance.directoryId,
  'entitlement': ?instance.entitlement?.toJson(),
  'history': ?instance.history?.map((e) => e.toJson()).toList(),
  'id': instance.id,
  'mine': instance.mine,
  'revision': ?Resource._write_revision(instance.revision),
  'school': instance.school,
  'short_code': instance.shortCode,
  'state': instance.state,
  'teacher_id': ?instance.teacherId,
  'term_id': ?instance.termId,
  'uploader': instance.uploader,
  'version': instance.version.toJson(),
};
