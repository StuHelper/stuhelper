// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'group_card_consent.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

GroupCardConsent _$GroupCardConsentFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'department',
      'gender',
      'grade',
      'name',
      'nickname',
      'school',
      'student_id',
    ],
    requiredKeys: const [
      'department',
      'gender',
      'grade',
      'name',
      'nickname',
      'school',
      'student_id',
    ],
    disallowNullValues: const [
      'department',
      'gender',
      'grade',
      'name',
      'nickname',
      'school',
      'student_id',
    ],
  );
  return GroupCardConsent(
    department: json['department'] as bool,
    gender: json['gender'] as bool,
    grade: json['grade'] as bool,
    name: json['name'] as bool,
    nickname: json['nickname'] as bool,
    school: json['school'] as bool,
    studentId: json['student_id'] as bool,
  );
}

Map<String, dynamic> _$GroupCardConsentToJson(GroupCardConsent instance) =>
    <String, dynamic>{
      'department': instance.department,
      'gender': instance.gender,
      'grade': instance.grade,
      'name': instance.name,
      'nickname': instance.nickname,
      'school': instance.school,
      'student_id': instance.studentId,
    };
