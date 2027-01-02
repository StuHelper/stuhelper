// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'directory_alias.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DirectoryAlias _$DirectoryAliasFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['from', 'retire_source', 'to'],
    requiredKeys: const ['from', 'to'],
    disallowNullValues: const ['from', 'retire_source', 'to'],
  );
  return DirectoryAlias(
    from: json['from'] as String,
    retireSource: json['retire_source'] as bool?,
    to: json['to'] as String,
  );
}

Map<String, dynamic> _$DirectoryAliasToJson(DirectoryAlias instance) =>
    <String, dynamic>{
      'from': instance.from,
      'retire_source': ?instance.retireSource,
      'to': instance.to,
    };
