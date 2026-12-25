// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'unread_by_box.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

UnreadByBox _$UnreadByBoxFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['interaction', 'review', 'system', 'verification'],
    requiredKeys: const ['interaction', 'review', 'system', 'verification'],
    disallowNullValues: const [
      'interaction',
      'review',
      'system',
      'verification',
    ],
  );
  return UnreadByBox(
    interaction: UnreadByBox._read_interaction(json['interaction']),
    review: UnreadByBox._read_review(json['review']),
    system: UnreadByBox._read_system(json['system']),
    verification: UnreadByBox._read_verification(json['verification']),
  );
}

Map<String, dynamic> _$UnreadByBoxToJson(UnreadByBox instance) =>
    <String, dynamic>{
      'interaction': ?UnreadByBox._write_interaction(instance.interaction),
      'review': ?UnreadByBox._write_review(instance.review),
      'system': ?UnreadByBox._write_system(instance.system),
      'verification': ?UnreadByBox._write_verification(instance.verification),
    };
