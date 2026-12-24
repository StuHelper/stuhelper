// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'capabilities.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Capabilities _$CapabilitiesFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['enabled', 'version'],
    requiredKeys: const ['enabled', 'version'],
    disallowNullValues: const ['version'],
  );
  return Capabilities(
    enabled: (json['enabled'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    version: json['version'] as String,
  );
}

Map<String, dynamic> _$CapabilitiesToJson(Capabilities instance) =>
    <String, dynamic>{'enabled': instance.enabled, 'version': instance.version};
