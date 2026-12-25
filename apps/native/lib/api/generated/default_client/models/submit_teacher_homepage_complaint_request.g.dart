// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'submit_teacher_homepage_complaint_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

SubmitTeacherHomepageComplaintRequest
_$SubmitTeacherHomepageComplaintRequestFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['category', 'reason'],
    requiredKeys: const ['category', 'reason'],
    disallowNullValues: const ['category', 'reason'],
  );
  return SubmitTeacherHomepageComplaintRequest(
    category: json['category'] as String,
    reason: json['reason'] as String,
  );
}

Map<String, dynamic> _$SubmitTeacherHomepageComplaintRequestToJson(
  SubmitTeacherHomepageComplaintRequest instance,
) => <String, dynamic>{
  'category': instance.category,
  'reason': instance.reason,
};
