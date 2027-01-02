// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'review_presentation.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ReviewPresentation _$ReviewPresentationFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['global_revision', 'rating_texts', 'revision'],
    requiredKeys: const ['global_revision', 'rating_texts', 'revision'],
    disallowNullValues: const ['global_revision', 'rating_texts', 'revision'],
  );
  return ReviewPresentation(
    globalRevision: ReviewPresentation._read_globalRevision(
      json['global_revision'],
    ),
    ratingTexts: Map<String, String>.from(json['rating_texts'] as Map),
    revision: ReviewPresentation._read_revision(json['revision']),
  );
}

Map<String, dynamic> _$ReviewPresentationToJson(ReviewPresentation instance) =>
    <String, dynamic>{
      'global_revision': ?ReviewPresentation._write_globalRevision(
        instance.globalRevision,
      ),
      'rating_texts': instance.ratingTexts,
      'revision': ?ReviewPresentation._write_revision(instance.revision),
    };
