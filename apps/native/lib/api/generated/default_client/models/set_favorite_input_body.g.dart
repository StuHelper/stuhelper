// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'set_favorite_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

SetFavoriteInputBody _$SetFavoriteInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['folder_id', 'target_id', 'target_kind'],
    requiredKeys: const ['target_id', 'target_kind'],
    disallowNullValues: const ['folder_id', 'target_id', 'target_kind'],
  );
  return SetFavoriteInputBody(
    folderId: json['folder_id'] as String?,
    targetId: json['target_id'] as String,
    targetKind: SetFavoriteInputBody._read_targetKind(json['target_kind']),
  );
}

Map<String, dynamic> _$SetFavoriteInputBodyToJson(
  SetFavoriteInputBody instance,
) => <String, dynamic>{
  'folder_id': ?instance.folderId,
  'target_id': instance.targetId,
  'target_kind': ?SetFavoriteInputBody._write_targetKind(instance.targetKind),
};
