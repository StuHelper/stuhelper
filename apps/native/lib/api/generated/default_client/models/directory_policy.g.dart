// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'directory_policy.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DirectoryPolicy _$DirectoryPolicyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'category_aliases',
      'cutoff_season',
      'cutoff_year',
      'excluded_category_names',
      'excluded_course_names',
      'hidden_category_names',
      'mode',
      'sports_category_name',
      'sports_course_names',
    ],
    requiredKeys: const [
      'category_aliases',
      'cutoff_season',
      'cutoff_year',
      'excluded_category_names',
      'excluded_course_names',
      'hidden_category_names',
      'mode',
      'sports_category_name',
      'sports_course_names',
    ],
    disallowNullValues: const [
      'category_aliases',
      'cutoff_season',
      'cutoff_year',
      'excluded_category_names',
      'excluded_course_names',
      'hidden_category_names',
      'mode',
      'sports_category_name',
      'sports_course_names',
    ],
  );
  return DirectoryPolicy(
    categoryAliases: (json['category_aliases'] as List<dynamic>)
        .map((e) => DirectoryAlias.fromJson(e as Map<String, dynamic>))
        .toList(),
    cutoffSeason: json['cutoff_season'] as String,
    cutoffYear: DirectoryPolicy._read_cutoffYear(json['cutoff_year']),
    excludedCategoryNames: (json['excluded_category_names'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    excludedCourseNames: (json['excluded_course_names'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    hiddenCategoryNames: (json['hidden_category_names'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    mode: DirectoryPolicy._read_mode(json['mode']),
    sportsCategoryName: json['sports_category_name'] as String,
    sportsCourseNames: (json['sports_course_names'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
  );
}

Map<String, dynamic> _$DirectoryPolicyToJson(
  DirectoryPolicy instance,
) => <String, dynamic>{
  'category_aliases': instance.categoryAliases.map((e) => e.toJson()).toList(),
  'cutoff_season': instance.cutoffSeason,
  'cutoff_year': ?DirectoryPolicy._write_cutoffYear(instance.cutoffYear),
  'excluded_category_names': instance.excludedCategoryNames,
  'excluded_course_names': instance.excludedCourseNames,
  'hidden_category_names': instance.hiddenCategoryNames,
  'mode': ?DirectoryPolicy._write_mode(instance.mode),
  'sports_category_name': instance.sportsCategoryName,
  'sports_course_names': instance.sportsCourseNames,
};
