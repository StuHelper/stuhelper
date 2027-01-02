// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'presentation_change.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PresentationChange _$PresentationChangeFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['expected_revision', 'rating_texts', 'reason'],
    requiredKeys: const ['expected_revision', 'rating_texts', 'reason'],
    disallowNullValues: const ['expected_revision', 'rating_texts', 'reason'],
  );
  return PresentationChange(
    expectedRevision: PresentationChange._read_expectedRevision(
      json['expected_revision'],
    ),
    ratingTexts: Map<String, String>.from(json['rating_texts'] as Map),
    reason: json['reason'] as String,
  );
}

Map<String, dynamic> _$PresentationChangeToJson(PresentationChange instance) =>
    <String, dynamic>{
      'expected_revision': ?PresentationChange._write_expectedRevision(
        instance.expectedRevision,
      ),
      'rating_texts': instance.ratingTexts,
      'reason': instance.reason,
    };
