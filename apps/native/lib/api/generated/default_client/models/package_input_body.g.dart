// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'package_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PackageInputBody _$PackageInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['file_ids'],
    requiredKeys: const ['file_ids'],
  );
  return PackageInputBody(
    fileIds: (json['file_ids'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
  );
}

Map<String, dynamic> _$PackageInputBodyToJson(PackageInputBody instance) =>
    <String, dynamic>{'file_ids': instance.fileIds};
