// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'homepage_photo_info.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

HomepagePhotoInfo _$HomepagePhotoInfoFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['height', 'url', 'width'],
    requiredKeys: const ['height', 'url', 'width'],
    disallowNullValues: const ['height', 'url', 'width'],
  );
  return HomepagePhotoInfo(
    height: HomepagePhotoInfo._read_height(json['height']),
    url: json['url'] as String,
    width: HomepagePhotoInfo._read_width(json['width']),
  );
}

Map<String, dynamic> _$HomepagePhotoInfoToJson(HomepagePhotoInfo instance) =>
    <String, dynamic>{
      'height': ?HomepagePhotoInfo._write_height(instance.height),
      'url': instance.url,
      'width': ?HomepagePhotoInfo._write_width(instance.width),
    };
