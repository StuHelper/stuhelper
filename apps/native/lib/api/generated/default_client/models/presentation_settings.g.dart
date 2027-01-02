// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'presentation_settings.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PresentationSettings _$PresentationSettingsFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'configured',
      'global_revision',
      'rating_texts',
      'revision',
    ],
    requiredKeys: const [
      'configured',
      'global_revision',
      'rating_texts',
      'revision',
    ],
    disallowNullValues: const [
      'configured',
      'global_revision',
      'rating_texts',
      'revision',
    ],
  );
  return PresentationSettings(
    configured: Map<String, String>.from(json['configured'] as Map),
    globalRevision: PresentationSettings._read_globalRevision(
      json['global_revision'],
    ),
    ratingTexts: Map<String, String>.from(json['rating_texts'] as Map),
    revision: PresentationSettings._read_revision(json['revision']),
  );
}

Map<String, dynamic> _$PresentationSettingsToJson(
  PresentationSettings instance,
) => <String, dynamic>{
  'configured': instance.configured,
  'global_revision': ?PresentationSettings._write_globalRevision(
    instance.globalRevision,
  ),
  'rating_texts': instance.ratingTexts,
  'revision': ?PresentationSettings._write_revision(instance.revision),
};
