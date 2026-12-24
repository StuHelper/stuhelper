// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'authorize_decision_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AuthorizeDecisionBody _$AuthorizeDecisionBodyFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'client_id',
      'code_challenge',
      'code_challenge_method',
      'decision',
      'granted_scopes',
      'redirect_uri',
      'response_type',
      'scope',
      'state',
    ],
    requiredKeys: const [
      'client_id',
      'code_challenge',
      'code_challenge_method',
      'decision',
      'redirect_uri',
      'response_type',
      'scope',
      'state',
    ],
    disallowNullValues: const [
      'client_id',
      'code_challenge',
      'code_challenge_method',
      'decision',
      'redirect_uri',
      'response_type',
      'scope',
      'state',
    ],
  );
  return AuthorizeDecisionBody(
    clientId: json['client_id'] as String,
    codeChallenge: json['code_challenge'] as String,
    codeChallengeMethod: AuthorizeDecisionBody._read_codeChallengeMethod(
      json['code_challenge_method'],
    ),
    decision: AuthorizeDecisionBody._read_decision(json['decision']),
    grantedScopes: (json['granted_scopes'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    redirectUri: json['redirect_uri'] as String,
    responseType: AuthorizeDecisionBody._read_responseType(
      json['response_type'],
    ),
    scope: json['scope'] as String,
    state: json['state'] as String,
  );
}

Map<String, dynamic> _$AuthorizeDecisionBodyToJson(
  AuthorizeDecisionBody instance,
) => <String, dynamic>{
  'client_id': instance.clientId,
  'code_challenge': instance.codeChallenge,
  'code_challenge_method': ?AuthorizeDecisionBody._write_codeChallengeMethod(
    instance.codeChallengeMethod,
  ),
  'decision': ?AuthorizeDecisionBody._write_decision(instance.decision),
  'granted_scopes': ?instance.grantedScopes,
  'redirect_uri': instance.redirectUri,
  'response_type': ?AuthorizeDecisionBody._write_responseType(
    instance.responseType,
  ),
  'scope': instance.scope,
  'state': instance.state,
};
