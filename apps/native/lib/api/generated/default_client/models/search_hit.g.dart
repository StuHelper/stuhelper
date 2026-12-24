// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'search_hit.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

SearchHit _$SearchHitFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'category',
      'category_id',
      'code',
      'credits',
      'department',
      'id',
      'kind',
      'name',
      'school',
      'short_code',
      'title',
    ],
    requiredKeys: const ['id', 'kind', 'name', 'school'],
    disallowNullValues: const [
      'category',
      'category_id',
      'code',
      'credits',
      'department',
      'id',
      'kind',
      'name',
      'school',
      'short_code',
      'title',
    ],
  );
  return SearchHit(
    category: json['category'] as String?,
    categoryId: json['category_id'] as String?,
    code: json['code'] as String?,
    credits: json['credits'] as num?,
    department: json['department'] as String?,
    id: json['id'] as String,
    kind: SearchHit._read_kind(json['kind']),
    name: json['name'] as String,
    school: json['school'] as String,
    shortCode: json['short_code'] as String?,
    title: json['title'] as String?,
  );
}

Map<String, dynamic> _$SearchHitToJson(SearchHit instance) => <String, dynamic>{
  'category': ?instance.category,
  'category_id': ?instance.categoryId,
  'code': ?instance.code,
  'credits': ?instance.credits,
  'department': ?instance.department,
  'id': instance.id,
  'kind': ?SearchHit._write_kind(instance.kind),
  'name': instance.name,
  'school': instance.school,
  'short_code': ?instance.shortCode,
  'title': ?instance.title,
};
