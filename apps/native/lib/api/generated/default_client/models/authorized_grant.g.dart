// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'authorized_grant.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AuthorizedGrant _$AuthorizedGrantFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'app_id',
      'app_state',
      'client_id',
      'created_at',
      'description',
      'grant_id',
      'homepage_url',
      'name',
      'scopes',
      'updated_at',
    ],
    requiredKeys: const [
      'app_id',
      'app_state',
      'client_id',
      'created_at',
      'description',
      'grant_id',
      'homepage_url',
      'name',
      'scopes',
      'updated_at',
    ],
    disallowNullValues: const [
      'app_id',
      'app_state',
      'client_id',
      'created_at',
      'description',
      'grant_id',
      'homepage_url',
      'name',
      'scopes',
      'updated_at',
    ],
  );
  return AuthorizedGrant(
    appId: json['app_id'] as String,
    appState: AuthorizedGrant._read_appState(json['app_state']),
    clientId: json['client_id'] as String,
    createdAt: AuthorizedGrant._read_createdAt(json['created_at']),
    description: json['description'] as String,
    grantId: json['grant_id'] as String,
    homepageUrl: json['homepage_url'] as String,
    name: json['name'] as String,
    scopes: (json['scopes'] as List<dynamic>).map((e) => e as String).toList(),
    updatedAt: AuthorizedGrant._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$AuthorizedGrantToJson(AuthorizedGrant instance) =>
    <String, dynamic>{
      'app_id': instance.appId,
      'app_state': ?AuthorizedGrant._write_appState(instance.appState),
      'client_id': instance.clientId,
      'created_at': ?AuthorizedGrant._write_createdAt(instance.createdAt),
      'description': instance.description,
      'grant_id': instance.grantId,
      'homepage_url': instance.homepageUrl,
      'name': instance.name,
      'scopes': instance.scopes,
      'updated_at': ?AuthorizedGrant._write_updatedAt(instance.updatedAt),
    };
