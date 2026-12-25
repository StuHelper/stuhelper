// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'teacher_homepage_public_response.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TeacherHomepagePublicResponse _$TeacherHomepagePublicResponseFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'can_manage',
      'contacts_available',
      'contacts_revealed',
      'page_visibility',
      'profile',
      'teacher_id',
      'teacher_short_code',
    ],
    requiredKeys: const [
      'can_manage',
      'contacts_available',
      'contacts_revealed',
      'page_visibility',
      'teacher_id',
      'teacher_short_code',
    ],
    disallowNullValues: const [
      'can_manage',
      'contacts_available',
      'contacts_revealed',
      'page_visibility',
      'profile',
      'teacher_id',
      'teacher_short_code',
    ],
  );
  return TeacherHomepagePublicResponse(
    canManage: json['can_manage'] as bool,
    contactsAvailable: json['contacts_available'] as bool,
    contactsRevealed: json['contacts_revealed'] as bool,
    pageVisibility: TeacherHomepagePublicResponse._read_pageVisibility(
      json['page_visibility'],
    ),
    profile: json['profile'] == null
        ? null
        : TeacherHomepageProfileView.fromJson(
            json['profile'] as Map<String, dynamic>,
          ),
    teacherId: json['teacher_id'] as String,
    teacherShortCode: json['teacher_short_code'] as String,
  );
}

Map<String, dynamic> _$TeacherHomepagePublicResponseToJson(
  TeacherHomepagePublicResponse instance,
) => <String, dynamic>{
  'can_manage': instance.canManage,
  'contacts_available': instance.contactsAvailable,
  'contacts_revealed': instance.contactsRevealed,
  'page_visibility': ?TeacherHomepagePublicResponse._write_pageVisibility(
    instance.pageVisibility,
  ),
  'profile': ?instance.profile?.toJson(),
  'teacher_id': instance.teacherId,
  'teacher_short_code': instance.teacherShortCode,
};
