// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'favorite_target.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

FavoriteTarget _$FavoriteTargetFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['target_id', 'target_kind'],
    requiredKeys: const ['target_id', 'target_kind'],
    disallowNullValues: const ['target_id', 'target_kind'],
  );
  return FavoriteTarget(
    targetId: json['target_id'] as String,
    targetKind: FavoriteTarget._read_targetKind(json['target_kind']),
  );
}

Map<String, dynamic> _$FavoriteTargetToJson(FavoriteTarget instance) =>
    <String, dynamic>{
      'target_id': instance.targetId,
      'target_kind': ?FavoriteTarget._write_targetKind(instance.targetKind),
    };
