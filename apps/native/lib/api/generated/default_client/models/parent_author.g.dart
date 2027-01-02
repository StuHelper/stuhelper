// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'parent_author.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ParentAuthor _$ParentAuthorFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'anonymous_label',
      'anonymous_seq',
      'display_name',
      'is_anonymous',
      'is_root_author',
    ],
    requiredKeys: const ['is_anonymous', 'is_root_author'],
    disallowNullValues: const [
      'anonymous_label',
      'anonymous_seq',
      'display_name',
      'is_anonymous',
      'is_root_author',
    ],
  );
  return ParentAuthor(
    anonymousLabel: json['anonymous_label'] as String?,
    anonymousSeq: ParentAuthor._read_anonymousSeq(json['anonymous_seq']),
    displayName: json['display_name'] as String?,
    isAnonymous: json['is_anonymous'] as bool,
    isRootAuthor: json['is_root_author'] as bool,
  );
}

Map<String, dynamic> _$ParentAuthorToJson(ParentAuthor instance) =>
    <String, dynamic>{
      'anonymous_label': ?instance.anonymousLabel,
      'anonymous_seq': ?ParentAuthor._write_anonymousSeq(instance.anonymousSeq),
      'display_name': ?instance.displayName,
      'is_anonymous': instance.isAnonymous,
      'is_root_author': instance.isRootAuthor,
    };
