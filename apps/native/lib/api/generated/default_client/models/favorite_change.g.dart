// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'favorite_change.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

FavoriteChange _$FavoriteChangeFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['affected'],
    requiredKeys: const ['affected'],
    disallowNullValues: const ['affected'],
  );
  return FavoriteChange(
    affected: FavoriteChange._read_affected(json['affected']),
  );
}

Map<String, dynamic> _$FavoriteChangeToJson(FavoriteChange instance) =>
    <String, dynamic>{
      'affected': ?FavoriteChange._write_affected(instance.affected),
    };
